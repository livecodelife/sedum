# Changelog

## 0.15.1

- **`sedum markers handover` now works on indented regions.** Handing over a region whose marker line is indented (a Java method inside a class, for example) cut the indentation's length off the end of the previous line, so the handover's replay check refused it. The opening marker line is now replaced from the region's own start, so the indentation is kept and the line before it is untouched. Regions at column 0 were never affected.

## 0.15.0

- **`sedum markers handover`** moves region ownership from one record to another after a record is split into per-function imprints, with no model call: it rewrites each named region's marker and moves its recording entry, refuses everything unless a replay of the result is byte-identical, and is a no-op when run twice (livecodelife/sedum#70). Run `sedum markers handover --generators G --records R --from OLD --to NEW --region <file>:<name>...` once per new imprint; use it for grown code (adopt is for unmarked files). See `docs/SPLITTING.md`, the README, `MARKER_V2.md` and `OPEN_QUESTIONS.md` §16. `sedum markers --help`, `sedum markers handover --help`, `sedum adopt --help` and the selection prompt now say when to use it.

## 0.14.0

- **gen_hash covers a record's shape.** sedum now reads the record's optional `shape` (the skeleton: one entry per file) and hands it to the shared provenance library, so a marker's `gen` is the same gen_hash graft and every other tool computes. Provenance bumped to dbb6d0d (the library change that added shape to gen_hash).
- A record with no shape (or an empty one) hashes exactly as it did in 0.13.0, so no marker moves: a golden test pins the 0.13.0 hash of every record in sedum's own `provenance/` and eval fixtures.
- A record that has a shape gets a new `gen` once, so `grow --check` reports its regions stale on the first run after upgrading; regenerating (or re-rendering a rendered region) writes the new gen.
- `shape` is now one of the keys sedum reads from a record, so a malformed shape is an error at load, as the library reports it. Only schema 2 records may carry one.

## 0.13.0

- **Convergence contract.** A package may declare an optional `convergence:` block that says how its language writes a stub that delegates to a helper, and how a file of placeholder helpers looks. `sedum convergence render --generators D --package P` reads `{files:[{path,imports,stubs}]}` on stdin and prints, per file, the synth path, the seed, the stub invocations (action, kwargs), helper signatures and the imports to add; `sedum convergence info` prints the extensions, comment prefix, synth suffix and placeholder. Load rejects a malformed block, including a seed that lacks the placeholder `graft: not converged`. Sedum's core knows no language: it renders the package's templates. A package with no block is unchanged, and no gen or package hash changes. A sedum older than this change cannot load a package that declares the block (`manifest_malformed`), because manifests are decoded strictly.
- A convergence block may declare `format:` (the go package runs `gofmt` over every stub and seed), `type_import:` (a seed imports the file's own types its signatures use) and `method_action`/`method_name`. Identifiers derived from a file stem are sanitised (`my-mod` gives `myMod`), an optional parameter (`n?`) is called without the `?`, `cmd/**` matches any depth, and the placeholder is checked in the rendered seed when the package loads.
- The `go` package declares its convergence block; a conformance test pins its output byte for byte to graft's golden stubs and seeds.
- New `typescript` generator package (Node strip-types: ESM, explicit `.ts` extensions): setFunction, setType, setVar, setConst, addImport, and a convergence block. Method stubs are exported `<Receiver>_<name>` functions taking the receiver first, because a helper in another module cannot be a method of the class.

## 0.12.2

- Selection sends no assistant turn for an empty model reply. A reply with no content (or only whitespace) is no longer put back in the next request as an empty assistant message, which the API refused with HTTP 400; the follow-up user message (completeness note, verification failure or rejection) is still sent, and the rejected, repair and completeness counts and limits are unchanged.

## 0.12.1

- The release publishes a Windows archive: `sedum_<version>_windows_amd64_slim.zip`, the slim build without the bundled model, listed in `checksums.txt`. There is no full Windows archive. It is built by CI for windows/amd64 only and has not been run on Windows. `install.sh` does not run on Windows; its unsupported-OS message and the README's Windows section say how to install.

## 0.12.0

- Sedum builds and runs on Windows: the verify step starts its shell and kills its process tree with Windows calls, and the Unix process-group calls moved to their own file.
- A real `sedum adopt` writes the per-record recordings, so a later `sedum grow --check` finds an adopted record current.

## 0.11.1

- `sedum evidence` no longer aborts when markers name a record that has no record file. It skips those regions, names each one (`skipped <id>: regions in <file>, no record file`), and still judges every real record; `--refresh` appends entries only for real records. A skipped region does not change the exit code, and the JSON report is unchanged.

## 0.11.0

- **Slim release archive.** Each platform now has a second archive, `sedum_<version>_<os>_<arch>_slim.tar.gz`, without the bundled model (the full archive is about 1.7 GB). `install.sh --no-model` (or `SEDUM_NO_MODEL=1`) installs it; the default stays the full archive, an unknown argument fails naming it before anything is downloaded, and a failure names the tag and archive. `checksums.txt` covers every archive.
- `sedum grow` with no `--model` or `--local-model` and no bundled model (a slim install) now says so and names the command that installs the full archive.
- A route folder in a record's `affected_scope` (`[id]`, `[...slug]`, `[[...sign-in]]`) now names a file, so `sedum grow --check` reads its regions instead of reporting nothing. Any other bracket is still a character class.

## 0.10.1

- `sedum check` recognises the REVISE001 refusal of provenance 3.0.0, which reports "is implemented: run 'provenance revise'" under that rule id instead of STATE001, so a pure regeneration or marker migration of an implemented record is waived again. The STATE001 form of earlier provenance is still recognised.
- `sedum check` skips, and reports, a pre-existing file its file template cannot reconcile, and treats the class of the record that owns it as unknown, so marker migrations of repositories that have hand-written files in a record's scope are waived. `sedum grow` still halts on such a file.

## 0.10.0

- **`sedum check`** runs `provenance check` on each commit of `--range` (or on the staged change) and waives only the findings it can prove come from a pure regeneration or a pure marker migration, so the checks that used to live in provenance now live here. Exit 0 means no finding is left, 1 that some are, 2 that provenance or git could not be run or read.
- **`sedum init`** creates `.sedum/context.md`, makes `.gitignore` ignore `.sedum/run.log`, and adds `generators/**` and `.sedum/**` to the `exclude_paths` of `.provenance.yml`; it is safe to run again.
- **`sedum hooks install`** writes sedum's own `commit-msg` and `pre-push` hooks (they run `sedum check`; the pre-push hook runs provenance's own pre-push hook first). A different hook already there is kept as `<name>.bak`.
- **`sedum evidence`** judges each record's code freshness from the regions and the record's committed evidence file, `.sedum/evidence/<record>.jsonl`; `--refresh` appends an entry for each stale or untracked record. Run it where `provenance evidence refresh --all` was used.
- `sedum grow --check` skips, and counts in its report, the scope paths no loaded package claims instead of failing on them.
- A provenance release that no longer knows about Sedum follows this one.

## 0.9.2

- `sedum markers migrate` replaces each file by renaming a staged replacement over it, with the file's own mode, so a file locked against writing (as `provenance reconcile` leaves the files of sealed records) is migrated and stays locked, and a failure while staging leaves the tree as it was: no file rewritten, no recording written, no temporary file left. A rename that fails after staging can still leave files already renamed in place.

## 0.9.1

- `sedum markers migrate` skips, and counts in its report, the scope paths no loaded package claims instead of failing on them, and judges a file's regions against the package that declares their actions.

## 0.9.0

- **Marker v2.** Every region is written with a marker that carries `"v":2`, an `id` object of its identifying kwargs, and `kwargs` and `body` hashes in place of the kwargs object. Each `grow` that writes also writes `.sedum/recordings/<record-id>.json` (or the directory `--record` names), which holds the kwargs a re-render needs; a missing recording costs a re-select, never a failure. `grow --check` reports a region whose text no longer matches its `body` as `edited` and fails; a re-render over a hand edit is refused, and `--force` overwrites it. v1 regions are listed as `unverifiable` and keep re-rendering from their own kwargs. `--record <file>.json` keeps re-selecting every record. `sedum markers migrate` rewrites an existing tree with no model. A v2 marker cannot be read by an older Sedum, so upgrade before sharing a tree. New corpora: `conformance/markers/v2cases.json` and `conformance/kwargshash/cases.json`.
- The marker walk (`grow`'s orphan scan, `sedum regions`) skips `node_modules`, `.next`, `vendor`, `dist` and `target` at any depth, so a checkout with large vendored trees is no longer read file by file. Add more with `exclude:` in `.sedum/config.yml` or `SEDUM_EXCLUDE`.
- A path pattern segment written exactly as the path's segment now matches it literally, so a path with bracket characters (a Next.js `[id]` or `[...slug]` route folder) is covered by the scope entry that names it; other bracket segments are still read as character classes.
- Two built-in transforms: `trimprefix:X` (strip a leading literal and the blanks after it) and `unparen` (strip one matching outer pair of parentheses).

## 0.8.0

The first release since 0.7.0 that understands provenance v2 records and can
bring an existing codebase under Sedum. `sedum --version` prints `0.8.0`, the
same value a recording carries in `sedum_version`.

### New

- **`sedum adopt`** brings existing files under Sedum without a model
  (design: `docs/ADOPT.md`). A generator package declares an adopter in its
  `sedum.yaml`: declarative (`unit_start`, `unit_end`, `header`, `actions`), an
  external `command:` (run only with `--allow-command-adopters`), or
  `builtin: go`, the Go adopter compiled into sedum (`go/parser`; gofmt-clean
  input, one unit per declaration, grouped imports via the new `setImports`
  action). Files it cannot adopt are skipped and named with a reason and line
  range; a file is kept only if stripping the markers gives back the original.
  The report prints the `provenance edit <imprint> --add-scope ...` lines that
  make `grow --check` see the adopted files. Limit in this release: root-level
  Go files must be `package main`.
- **Hash-aware grow.** Markers carry `gen` (a hash of the record) and `pkg` (a
  hash of the action and its templates); `grow` skips a current record,
  re-renders one whose template changed, and re-selects one whose record
  changed, per record, with `--force`, `--check`, `--prune-orphans`, and
  region ownership by record. Provenance v2 records are read through the
  provenance library (`github.com/livecodelife/provenance`).
- **`grow --repair N`** sends a selection back, with the output, when a project
  verification command (`.sedum/config.yml` or `--verify`) fails it.
- **`sedum generators install`** and a built-in `go` generator package, so a Go
  project needs no generator directory to start.
- **The grow log.** Every `sedum grow` that writes appends one line per record
  to `.sedum/grow.jsonl` (model, calls, retries, repairs, tokens, literal vs
  declarative invocations, region counts, outcome); `sedum grow-log` summarizes
  it per model. `SEDUM_GROW_LOG=<path>|off` and `SEDUM_GROW_LOG_SKIPS=1`
  control it; keep the file out of git (`.sedum/*`).
- `replay --restamp-gen`, `grow --execute --check`, an orphan-region summary
  (`--orphans` for the full list), and a clear error for a file no template
  matches.
- **Evals.** `evals/lifecycle` (the runnable hash-aware-grow demo) and
  `evals/design` (how much design a cheap model does from a behaviour-only
  intent; first result in `evals/design/README.md`). Neither is part of the
  binary.

### Changed

- CI gates on `provenance lint` and on every commit satisfying its records.
- Generated provenance files are collapsed in diffs (`.gitattributes`).

### Upgrading

Install the release with `install.sh` (it verifies `checksums.txt`) or
`go install github.com/livecodelife/sedum/cmd/sedum@v0.8.0`. Markers written before
hash-aware grow carry no `gen`/`pkg`; one `sedum grow --stamp` makes them current
with no model call.
