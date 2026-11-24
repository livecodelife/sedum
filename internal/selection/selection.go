// Package selection runs Phases 4 and 5: it asks a model which actions to
// invoke, and holds the answer to the catalog's declared schema.
//
// This is the only place in Sedum a model is consulted, and the only place
// anything is non-deterministic. Everything downstream consumes the validated
// invocation list and nothing else, which is what makes the rest of the run a
// pure function of that list and the generator packages.
//
// The model's job is bounded to selection: it picks actions from a closed
// vocabulary and binds their arguments. It does not write code, choose file
// paths, or decide structure. That boundary is what makes every failure mode
// here machine-checkable before anything runs, and it is why a wrong answer
// costs one model call rather than a compile, a service start, and a test run.
package selection

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/livecodelife/sedum/internal/catalog"
	"github.com/livecodelife/sedum/internal/expand"
	"github.com/livecodelife/sedum/internal/inject"
	"github.com/livecodelife/sedum/internal/recording"
	"github.com/livecodelife/sedum/internal/resolve"
	"github.com/livecodelife/sedum/internal/runlog"
)

// Roles in a model conversation.
const (
	RoleSystem    = "system"
	RoleUser      = "user"
	RoleAssistant = "assistant"
)

// Message is one turn. It is Sedum's own shape rather than the client
// library's, so that the retry loop and the prompt are testable without a
// server and without go-openai's types reaching the rest of the package.
type Message struct {
	Role    string
	Content string

	// CacheBreak, when positive, is a byte offset into Content: the bytes
	// before it are the stable prefix of the request. Content always holds the
	// whole text, so a client that ignores CacheBreak sends exactly what it
	// would without it. Only --prompt-cache sets it.
	CacheBreak int
}

// Completion is one model response: the message, and what the call cost.
//
// The counts are what the server already reported and Sedum used to drop at the
// client boundary. A call count says how many times the model was asked; this
// says what each asking cost, which is the difference between knowing that one
// case is slower and knowing whether its prompt or its answer is the reason
// (prov-2026-096a4d4b).
type Completion struct {
	Content string

	// PromptTokens and CompletionTokens are the server's own accounting.
	//
	// Zero means the server reported none - not every endpoint fills the usage
	// block - and a caller must keep that distinction rather than averaging a
	// zero in as though it were measured.
	PromptTokens     int
	CompletionTokens int
}

// Client is the model.
//
// It is an interface for two reasons that matter equally: the retry loop is the
// part most worth testing and the part least worth a network call to test, and
// the structured-output contract must not quietly become a tool-calling one.
//
// Completion is text and two integers, which keeps that second property exactly.
// It was never "returns a string" that mattered - it was that the return carries
// no channel for anything but the answer, and there is nothing in a token count
// a tool call can arrive through.
type Client interface {
	Complete(ctx context.Context, messages []Message) (Completion, error)
}

// Request is one provenance record's Phase 4 input.
//
// Files is the run's Phase 3 output for this record. It decides two things: the
// packages the catalog is drawn from, and the paths an action is allowed to
// resolve to. Nothing else about the run is visible to the model.
type Request struct {
	RecordID    string
	Intent      string
	Constraints []string
	Files       []resolve.File

	// Prompt is caller-supplied text (--prompt, --prompt-file), verbatim. It is
	// advisory context for the supplementary section of the prompt and never
	// authorizes anything (prov-2026-e4bab53b). Blank means none.
	Prompt string

	// Prior is this record's invocations from an earlier recording
	// (--prior-recording), shown in the same section. Context only: it is not
	// replayed, executed or trusted (prov-2026-8602b702). A re-selected record
	// with no --prior-recording gets them rebuilt from its own markers
	// (prov-2026-cc73cf61).
	Prior []recording.Invocation

	// Present are the regions other records already own in this record's
	// files. The prompt lists them as already present, so the model does not
	// select a region another record owns - which Phase 7 would refuse
	// (prov-2026-cc73cf61).
	Present []Present

	// PromptCache puts the catalog first in the user message and marks it as
	// the cacheable prefix. Select sets it from Options.PromptCache.
	PromptCache bool
}

// Present is one region another record owns, as the prompt names it: where it
// is, what action wrote it, the kwargs that identify it, and whose it is. No
// hash: whether it is current is grow's business, not the model's.
type Present struct {
	Path    string
	Action  string
	Variant string
	Kwargs  map[string]any
	Owner   string
}

// Options bound and observe the loop.
type Options struct {
	// Retries is how many times a rejected response may be re-prompted. Zero
	// means the first response is the only one.
	Retries int

	// Variables are the run's values for the project facts packages declare.
	//
	// They are here only because the completeness check expands the answer to
	// learn which anchors it fills, and expansion renders injects_into. They
	// never reach the catalog or the prompt: a variable is a fact the model
	// cannot know and must not be asked for, which is the whole reason it is
	// supplied by the run (prov-2026-6fc3d13d).
	Variables map[string]string

	// Log is the run log. A nil log discards.
	Log *runlog.Log

	// FullCatalog turns off the authorized-path filter and embeds every
	// exposed action in the prompt, exactly as every version before this one
	// did. It exists so that today's prompt can still be reproduced - for a
	// side-by-side comparison, or for the eval harness measuring the filter's
	// effect - and it changes nothing about validation either way.
	FullCatalog bool

	// PromptCache asks for the catalog to lead the user message and be marked
	// as a cacheable prefix. Off by default: the prompt is then byte-for-byte
	// what it has always been.
	PromptCache bool

	// Output is the directory the run's files live under. The syntax check
	// reads each file from it to apply the answer in memory
	// (prov-2026-5403d162).
	Output string

	// Repair is how many times an answer that passed every check may be sent
	// back because the project's own verification failed on it. It is a budget
	// apart from Retries: Retries answers "was it valid", Repair answers "did
	// it work" (prov-2026-b5c21813). Meaningful only with Verify.
	Repair int

	// Verify, when set, is given the files Phase 7 would write for an answer
	// that passed every other check. It returns a message describing what
	// failed, or the empty string when everything passed.
	Verify func(ctx context.Context, candidate map[string]string) (string, error)
}

// Answer is what one record's selection produced, and what it cost.
//
// The counts are here rather than only in the run log because the loop is the
// only thing that knows them, and a caller reconstructing them from the outside
// has nothing to reconstruct from but a clock - which is calls multiplied by an
// unknown and varying per-call cost (prov-2026-0811425c).
type Answer struct {
	Invocations []recording.Invocation

	// Calls is every model call this record cost, including the rejected
	// answers and the completeness observation.
	Calls int

	// Rejected is how many answers Phase 5 refused.
	//
	// It is what makes first-call validity recoverable at any retry budget: a
	// record with no rejections validated on its first call, whatever the
	// budget would have allowed.
	Rejected int

	// Completeness is the observation call: 0 or 1.
	//
	// Counted apart from Rejected because it draws from its own budget
	// (prov-2026-6d87dc11) and because the answer that earned it was valid.
	// Folding the two together would report a complete answer as a rejected
	// one.
	Completeness int

	// Repairs is how many times the project's verification failed an answer
	// and sent it back (prov-2026-b5c21813).
	Repairs int

	// PromptTokens and CompletionTokens are what the calls cost, summed across
	// them, as the server accounted for it.
	//
	// Beside Calls rather than instead of it: a call is what a retry budget is
	// spent from, and tokens are what a call costs. Neither derives the other,
	// and the two together are what says whether a slow case has a long prompt
	// or a long answer (prov-2026-096a4d4b). Zero means the server reported
	// nothing, which is not the same as a call that cost nothing.
	PromptTokens     int
	CompletionTokens int
}

// Rejection is an answer Phase 5 refused every time it asked.
//
// It is a type rather than a message so that a caller can tell it from a
// transport failure without matching on text. The two are different
// measurements - a model that chose badly and a server that was not there - and
// the harness classified them by matching "did not validate" until this existed.
type Rejection struct {
	RecordID string
	Retries  int

	// Attempts is every rejected answer with its violations, kept whole. A
	// model making a different mistake each time and one making the same
	// mistake three times are different problems with different fixes.
	Attempts []Attempt

	// Calls, Rejected, Completeness and the token counts are Answer's for a
	// record that never produced one, so cost is reported for the samples that
	// failed as well as the samples that did not - and a sample that spent its
	// whole budget being refused is the expensive one.
	Calls            int
	Rejected         int
	Completeness     int
	PromptTokens     int
	CompletionTokens int
}

// Attempt is one rejected answer.
type Attempt struct {
	Number     int
	Violations []Violation
}

func (e *Rejection) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "record %s: the model's output did not validate within %d attempt(s)",
		e.RecordID, e.Retries+1)

	for _, a := range e.Attempts {
		fmt.Fprintf(&b, "\n\n  attempt %d:", a.Number)
		for _, v := range a.Violations {
			fmt.Fprintf(&b, "\n    %s", v)
		}
	}
	return b.String()
}

// Select runs one record's model call and validates the result.
//
// One call per record. The prompt carries the record's intent, its constraints,
// the paths created for it, and the catalog - the union of exposed actions
// across every package those paths resolved to.
//
// A rejected response is re-prompted with the specific violations appended,
// which is the whole reason Phase 5's checks are individually specific: the
// loop's value is that the model is told exactly what was wrong, and a generic
// "invalid output" would spend a call teaching it nothing.
//
// A transport failure is not re-prompted. Nothing about a connection error is
// the model's to correct, and retrying it would silently consume the budget
// reserved for the mistakes that are.
func Select(ctx context.Context, client Client, req Request, opts Options) (Answer, error) {
	packages := expand.Packages(req.Files)
	cat := catalog.Build(packages, catalog.Options{})

	log := opts.Log
	if log == nil {
		log = runlog.Discard()
	}

	// What the model is shown may be narrower than what validation holds it
	// to. Filtering only decides what reaches the prompt; an invocation that
	// somehow named a filtered-out action is still checked against cat, the
	// full catalog, exactly as if nothing here had run.
	promptCat := cat
	if !opts.FullCatalog {
		var removed []catalog.Removal
		promptCat, removed = catalog.FilterForRecord(cat, authorizedPaths(req.Files))
		for _, r := range removed {
			log.Info("action removed from prompt", "record", req.RecordID,
				"action", r.Action, "package", r.Package, "reason", r.Reason)
		}
		if len(promptCat.Actions) == 0 {
			return Answer{}, fmt.Errorf(
				"record %s: filtering the catalog to this record's authorized paths (%s) leaves no action to offer the model; "+
					"every exposed action's injects_into can only resolve outside them",
				req.RecordID, quoteList(authorizedPaths(req.Files)))
		}
	}

	// --response-schema (prov-2026-91c54941): resolved once per record, before
	// the retry loop, both because the schema is deterministic across
	// attempts and because a client that cannot honor it should fail before
	// any call is made rather than mid-retry.
	//
	// The marker is on the Client itself, not on Options, so that wiring this
	// through the pipeline package - which only ever forwards a Client
	// unchanged - needs no change of its own: grow.go wraps whichever Client
	// it built with WithResponseSchema, and this is the one place that
	// recognizes the wrapper.
	var schemaClient SchemaCapable
	var responseSchema []byte
	if rs, ok := client.(*responseSchemaClient); ok {
		capable, ok := rs.Client.(SchemaCapable)
		if !ok {
			return Answer{}, fmt.Errorf(
				"record %s: --response-schema requires a client that supports structured output (response_format), and %T does not implement it; "+
					"never falling back to an unconstrained call, since that would hide exactly what a caller who opted in needs to know",
				req.RecordID, rs.Client)
		}
		schemaClient = capable

		schema, err := promptCat.ResponseSchema()
		if err != nil {
			return Answer{}, fmt.Errorf("record %s: compiling --response-schema from this record's catalog: %w", req.RecordID, err)
		}
		responseSchema = schema
		// Logged whole, the same way the prompt and the raw response already
		// are below, so a run made with --response-schema is reproducible
		// from the log alone.
		log.Info("response schema compiled", "record", req.RecordID, "schema", string(responseSchema))
	}

	req.PromptCache = opts.PromptCache
	prompt, err := Prompt(req, promptCat)
	if err != nil {
		return Answer{}, err
	}
	messages := prompt

	// Two budgets, deliberately separate. A validation retry says the answer
	// was wrong; a completeness re-prompt says it may be incomplete. Exhausting
	// one must not consume the other, and they are reported differently
	// (prov-2026-6d87dc11).
	var rejected []Attempt
	askedForCompleteness := false

	// Counted here rather than derived by the caller, because this loop is the
	// only thing that can tell a rejected answer from a completeness
	// observation after the fact.
	var answer Answer

	for i := 0; ; i++ {
		log.Info("invoking model", "record", req.RecordID, "attempt", i+1,
			"actions", len(cat.Actions), "files", len(req.Files))
		// The prompt is logged as well as the response. "Why did the model
		// pick nothing?" is the question a package author asks most, and it
		// is unanswerable from the response alone - the catalog it was shown
		// is usually where the answer is.
		log.Info("model prompt", "record", req.RecordID, "attempt", i+1,
			"prompt", messages[len(messages)-1].Content)

		var raw Completion
		var err error
		if schemaClient != nil {
			raw, err = schemaClient.CompleteWithSchema(ctx, messages, "sedum_invocations", responseSchema)
		} else {
			raw, err = client.Complete(ctx, messages)
		}
		answer.Calls++
		if err != nil {
			// A transport failure is not the model's mistake and is not a
			// Rejection. Its counts go with it: a call that never returned an
			// answer is not a cost attributable to a selection.
			return Answer{}, fmt.Errorf("record %s: model call failed on attempt %d: %w", req.RecordID, i+1, err)
		}
		answer.PromptTokens += raw.PromptTokens
		answer.CompletionTokens += raw.CompletionTokens
		log.Info("model responded", "record", req.RecordID, "attempt", i+1,
			"response", raw.Content,
			"prompt_tokens", raw.PromptTokens, "completion_tokens", raw.CompletionTokens)

		invocations, violations := decode(raw.Content)
		if len(violations) == 0 {
			violations = validate(cat, packages, req.Files, invocations)
		}
		// Files a package checks with a built-in syntax checker must pass it,
		// and a failure is put to the model like any other broken rule
		// (prov-2026-5403d162).
		if len(violations) == 0 {
			violations = CheckSyntaxReconciled(req.RecordID, req.Files, invocations, opts.Variables, opts.Output)
		}
		if len(violations) == 0 {
			log.Info("model output validated", "record", req.RecordID,
				"attempt", i+1, "invocations", len(invocations))

			// The answer is valid either way. What remains is whether it is
			// complete, which is a question rather than a verdict: the model
			// keeps the judgment and simply stops making it blind. A response
			// leaving nothing unfilled is never re-prompted, so the case that
			// was already complete costs nothing.
			//
			// Nor is a difference the model could not have closed: an anchor
			// no action in the run targets is already excluded upstream, so a
			// package whose templates plant a region reserved for a later
			// record earns no call here at all (prov-2026-206fa618).
			if !askedForCompleteness {
				unfilled := withoutPresent(expand.Unfilled(req.RecordID, req.Files, invocations, opts.Variables), req)
				if len(unfilled) > 0 {
					askedForCompleteness = true
					answer.Completeness = 1
					log.Info("selection leaves anchors unfilled", "record", req.RecordID,
						"attempt", i+1, "unfilled", anchorSummary(unfilled))
					messages = appendTurn(messages, raw.Content, note(unfilled))
					continue
				}
			}
			if opts.Verify != nil {
				candidate := candidateOf(req, invocations, opts)
				if len(candidate) > 0 {
					failure, err := opts.Verify(ctx, candidate)
					if err != nil {
						return Answer{}, fmt.Errorf("record %s: verifying the selection: %w", req.RecordID, err)
					}
					if failure != "" {
						log.Info("selection failed verification", "record", req.RecordID,
							"attempt", i+1, "repairs", answer.Repairs, "failure", failure)
						if answer.Repairs >= opts.Repair {
							return Answer{}, &VerifyError{
								RecordID: req.RecordID, Repairs: answer.Repairs, Calls: answer.Calls, Rejected: answer.Rejected,
								Completeness: answer.Completeness, PromptTokens: answer.PromptTokens, CompletionTokens: answer.CompletionTokens,
								Failure: failure,
							}
						}
						answer.Repairs++
						messages = appendTurn(messages, raw.Content, failure)
						continue
					}
				}
			}
			answer.Invocations = invocations
			return answer, nil
		}

		for _, v := range violations {
			log.Info("model output rejected", "record", req.RecordID, "attempt", i+1,
				"rule", v.Rule, "detail", v.Detail)
		}
		rejected = append(rejected, Attempt{Number: i + 1, Violations: violations})
		answer.Rejected++
		if len(rejected) > opts.Retries {
			return Answer{}, &Rejection{
				RecordID:         req.RecordID,
				Retries:          opts.Retries,
				Attempts:         rejected,
				Calls:            answer.Calls,
				Rejected:         answer.Rejected,
				Completeness:     answer.Completeness,
				PromptTokens:     answer.PromptTokens,
				CompletionTokens: answer.CompletionTokens,
			}
		}

		// The rejected response stays in the conversation. Re-prompting with
		// the violations but without what they refer to would ask the model to
		// correct something it can no longer see.
		messages = appendTurn(messages, raw.Content, rejection(violations))
	}
}

// appendTurn adds the model's reply, when it holds text, and then the user
// message that answers it. An empty or whitespace-only reply is not sent back
// as an assistant message, which the API refuses.
func appendTurn(messages []Message, reply, user string) []Message {
	if strings.TrimSpace(reply) != "" {
		messages = append(messages, Message{Role: RoleAssistant, Content: reply})
	}
	return append(messages, Message{Role: RoleUser, Content: user})
}

// candidateOf is every file Phase 7 would write for an answer, keyed by path:
// the files the invocations touch as they would read, and the files Phase 3
// created for the record that no invocation touched.
func candidateOf(req Request, invocations []recording.Invocation, opts Options) map[string]string {
	if len(invocations) == 0 {
		return nil
	}
	unwritten := map[string]string{}
	for _, f := range req.Files {
		if f.Unmanaged || f.Package == nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(opts.Output, filepath.FromSlash(f.Path))); err != nil {
			unwritten[f.Path] = f.Rendered
		}
	}
	// A selection that cannot be applied at all - an ownership conflict, a
	// missing anchor - is not verified: Phase 7 reports it with its own
	// diagnostic, as the syntax check leaves it to do.
	expanded, err := expand.Expand(req.RecordID, req.Files, invocations, opts.Variables)
	if err != nil {
		return nil
	}
	buffers, err := inject.Preview(expanded, inject.Options{Output: opts.Output, Unwritten: unwritten})
	if err != nil {
		return nil
	}
	for path, content := range unwritten {
		if _, ok := buffers[path]; !ok {
			buffers[path] = content
		}
	}
	return buffers
}
