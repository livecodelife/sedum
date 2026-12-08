package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sedum markers handover: after a record is split into per-function records,
// the regions move from the old record to the new ones with no model, with no
// change to any region's text, and a replay of the recordings afterwards gives
// the same bytes.

const (
	hoOld   = "prov-2026-aaaaaaa1"
	hoFirst = "prov-2026-aaaaaaa2"
	hoOther = "prov-2026-aaaaaaa3"
)

const hoSource = `package x

import "fmt"

// A says a.
func A() string {
	return fmt.Sprint("a")
}

// B says b.
func B() string {
	return fmt.Sprint("b")
}

// T is a thing.
type T struct{}

// Name names the thing.
func (t T) Name() string {
	return "t"
}
`

type hoFixture struct {
	root, gens, recs string
}

func hoRecord(id string) string {
	return "id: " + id + "\ntype: imprint\nstatus: draft\nversion: 1\ncreated_at: \"2026-12-02\"\nintent: |\n  Say things.\naffected_scope:\n  - pkg/x/x.go\n"
}

// newHoFixture adopts a Go file with four units under hoOld, then adds the
// records the old one is split into.
func newHoFixture(t *testing.T) hoFixture {
	t.Helper()
	return newHoFixtureWith(t, filepath.Join("..", "..", "generators"))
}

// noSyntaxGenerators copies the go generator package into a fresh directory with
// its syntax checker removed, so a file the checker would call not gofmt-clean
// (an indented marker layout, as in a class body) can still be handed over.
func noSyntaxGenerators(t *testing.T) string {
	t.Helper()
	src := filepath.Join("..", "..", "generators", "go")
	dst := filepath.Join(t.TempDir(), "go")
	err := filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if info.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if rel == "sedum.yaml" {
			if !strings.Contains(string(b), "\nsyntax: go\n") {
				t.Fatal("the go package no longer declares a syntax checker; update this helper")
			}
			b = []byte(strings.Replace(string(b), "\nsyntax: go\n", "\n", 1))
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(dst)
}

func newHoFixtureWith(t *testing.T, gens string) hoFixture {
	t.Helper()
	root := writeFiles(t, map[string]string{
		"pkg/x/x.go":                hoSource,
		"records/" + hoOld + ".yml": hoRecord(hoOld),
	})
	f := hoFixture{root: root, gens: gens, recs: filepath.Join(root, "records")}
	out, err := exec(t, "adopt", "--generators", f.gens, "--records", f.recs, "--output", root, "pkg/x/x.go")
	if err != nil {
		t.Fatalf("adopt: %v\n%s", err, out)
	}
	for _, id := range []string{hoFirst, hoOther} {
		if err := os.WriteFile(filepath.Join(f.recs, id+".yml"), []byte(hoRecord(id)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func (f hoFixture) handover(t *testing.T, to string, extra ...string) (string, error) {
	t.Helper()
	args := []string{"markers", "handover", "--generators", f.gens, "--records", f.recs, "--output", f.root, "--from", hoOld, "--to", to}
	return exec(t, append(args, extra...)...)
}

func (f hoFixture) source(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(f.root, "pkg", "x", "x.go"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (f hoFixture) recording(t *testing.T, id string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(f.root, ".sedum", "recordings", id+".json"))
	if err != nil {
		return ""
	}
	return string(b)
}

// owner is the record the marker of the named function names.
func (f hoFixture) owner(t *testing.T, line string) string {
	t.Helper()
	text := f.source(t)
	at := strings.Index(text, line)
	if at < 0 {
		t.Fatalf("%q is not in the file", line)
	}
	open := strings.LastIndex(text[:at], "// sedum:")
	rest := text[open:at]
	i := strings.Index(rest, `"record":"`)
	if i < 0 {
		t.Fatalf("no record on the marker before %q", line)
	}
	rest = rest[i+len(`"record":"`):]
	return rest[:strings.Index(rest, `"`)]
}

func TestHandoverMovesNamedRegionsAndKeepsTheirText(t *testing.T) {
	f := newHoFixture(t)
	before := f.source(t)

	out, err := f.handover(t, hoFirst, "--region", "pkg/x/x.go:A", "--region", "pkg/x/x.go:T.Name")
	if err != nil {
		t.Fatalf("handover: %v\n%s", err, out)
	}
	for _, want := range []string{"handed over pkg/x/x.go:A  setFunction", "handed over pkg/x/x.go:T.Name  setMethod", "2 regions handed over"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if got := f.owner(t, "func A()"); got != hoFirst {
		t.Errorf("A is owned by %s, want %s", got, hoFirst)
	}
	if got := f.owner(t, "func (t T) Name()"); got != hoFirst {
		t.Errorf("Name is owned by %s, want %s", got, hoFirst)
	}
	if got := f.owner(t, "func B()"); got != hoOld {
		t.Errorf("B is owned by %s, want it left with %s", got, hoOld)
	}
	if stripMarkers(f.source(t)) != stripMarkers(before) {
		t.Error("a region's text changed")
	}
	if rec := f.recording(t, hoFirst); !strings.Contains(rec, `"name": "A"`) || !strings.Contains(rec, `"name": "Name"`) {
		t.Errorf("the new record's recording lacks the moved invocations:\n%s", rec)
	}
	if rec := f.recording(t, hoOld); strings.Contains(rec, `"name": "A"`) || !strings.Contains(rec, `"name": "B"`) {
		t.Errorf("the old record's recording was not split:\n%s", rec)
	}
}

func stripMarkers(text string) string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if !strings.Contains(line, "sedum:") {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

func TestHandoverLeavesTheTreeReplayableAndCheckClean(t *testing.T) {
	f := newHoFixture(t)
	if out, err := f.handover(t, hoFirst, "--region", "pkg/x/x.go:A", "--region", "pkg/x/x.go:fmt"); err != nil {
		t.Fatalf("handover: %v\n%s", err, out)
	}
	if out, err := f.handover(t, hoOther, "--region", "pkg/x/x.go:B"); err != nil {
		t.Fatalf("handover: %v\n%s", err, out)
	}
	after := f.source(t)

	for _, id := range []string{hoFirst, hoOther, hoOld} {
		rec := filepath.Join(f.root, ".sedum", "recordings", id+".json")
		out, err := exec(t, "grow", "--generators", f.gens, "--records", f.recs, "--output", f.root, "--execute", rec)
		if err != nil {
			t.Fatalf("replay %s: %v\n%s", id, err, out)
		}
	}
	if f.source(t) != after {
		t.Error("a replay after the handover changed the file")
	}
	out, err := exec(t, "grow", "--generators", f.gens, "--records", f.recs, "--output", f.root, "--check")
	if err != nil {
		t.Fatalf("grow --check: %v\n%s", err, out)
	}
	for _, id := range []string{hoFirst, hoOther} {
		if !strings.Contains(out, "current    "+id) {
			t.Errorf("%s is not current:\n%s", id, out)
		}
	}
}

func TestHandoverIsIdempotent(t *testing.T) {
	f := newHoFixture(t)
	if out, err := f.handover(t, hoFirst, "--region", "pkg/x/x.go:A"); err != nil {
		t.Fatalf("handover: %v\n%s", err, out)
	}
	source, rec := f.source(t), f.recording(t, hoFirst)

	out, err := f.handover(t, hoFirst, "--region", "pkg/x/x.go:A")
	if err != nil {
		t.Fatalf("second handover: %v\n%s", err, out)
	}
	if !strings.Contains(out, "left pkg/x/x.go:A  setFunction: already owned by "+hoFirst) || !strings.Contains(out, "0 regions handed over, 1 already owned") {
		t.Errorf("the second run did not report the region as already owned:\n%s", out)
	}
	if f.source(t) != source || f.recording(t, hoFirst) != rec {
		t.Error("the second run changed something")
	}
}

func TestHandoverDryRunWritesNothing(t *testing.T) {
	f := newHoFixture(t)
	source, rec := f.source(t), f.recording(t, hoOld)
	out, err := f.handover(t, hoFirst, "--region", "pkg/x/x.go:A", "--dry-run")
	if err != nil {
		t.Fatalf("handover --dry-run: %v\n%s", err, out)
	}
	if !strings.Contains(out, "would hand over pkg/x/x.go:A") {
		t.Errorf("the dry run did not report the move:\n%s", out)
	}
	if f.source(t) != source || f.recording(t, hoOld) != rec || f.recording(t, hoFirst) != "" {
		t.Error("the dry run wrote something")
	}
}

func TestHandoverRefusesAndWritesNothing(t *testing.T) {
	f := newHoFixture(t)
	if err := os.WriteFile(filepath.Join(f.recs, "prov-2026-aaaaaaa4.yml"), []byte("id: prov-2026-aaaaaaa4\ntype: imprint\nstatus: draft\nversion: 1\ncreated_at: \"2026-12-02\"\nintent: |\n  Elsewhere.\naffected_scope:\n  - other/y.go\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := f.handover(t, hoOther, "--region", "pkg/x/x.go:B"); err != nil {
		t.Fatalf("handover: %v\n%s", err, out)
	}
	source := f.source(t)

	for _, tc := range []struct {
		name  string
		to    string
		args  []string
		wants string
	}{
		{"a region another record owns", hoFirst, []string{"--region", "pkg/x/x.go:B"}, "is owned by " + hoOther},
		{"a region that does not exist", hoFirst, []string{"--region", "pkg/x/x.go:Nope"}, "no v2 region of that name"},
		{"a record that does not exist", "prov-2026-ffffffff", []string{"--region", "pkg/x/x.go:A"}, "is not in the records directory"},
		{"a record whose scope lacks the file", "prov-2026-aaaaaaa4", []string{"--region", "pkg/x/x.go:A"}, "does not authorize pkg/x/x.go"},
		{"a malformed region", hoFirst, []string{"--region", "A"}, "is not <file>:<name>"},
		{"one good region and one bad one", hoFirst, []string{"--region", "pkg/x/x.go:A", "--region", "pkg/x/x.go:B"}, "is owned by " + hoOther},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := f.handover(t, tc.to, tc.args...)
			if err == nil {
				t.Fatalf("handover succeeded:\n%s", out)
			}
			if !strings.Contains(err.Error(), tc.wants) {
				t.Errorf("error %q lacks %q", err, tc.wants)
			}
			if f.source(t) != source {
				t.Error("a refused handover changed the file")
			}
		})
	}
}

func TestHandoverRefusesAHandEditedRegion(t *testing.T) {
	f := newHoFixture(t)
	path := filepath.Join(f.root, "pkg", "x", "x.go")
	edited := strings.Replace(f.source(t), `fmt.Sprint("a")`, `fmt.Sprint("changed")`, 1)
	if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := f.handover(t, hoFirst, "--region", "pkg/x/x.go:A")
	if err == nil || !strings.Contains(err.Error(), "does not match its body hash") {
		t.Fatalf("err = %v, want a body hash refusal", err)
	}
	if f.source(t) != edited {
		t.Error("a refused handover changed the file")
	}
}

func TestHandoverNeedsItsFlags(t *testing.T) {
	_, err := exec(t, "markers", "handover", "--generators", "g", "--records", "r", "--from", hoOld, "--to", hoFirst)
	wantErr(t, err, "region")
}

// A region whose marker lines are indented (a member inside a class body, say)
// keeps its indentation and leaves the line before it alone. The fixture indents
// the marker lines of B in place, which leaves B's body, and so its hash, as it was.
func TestHandoverKeepsAnIndentedRegionsIndentationAndThePreviousLine(t *testing.T) {
	f := newHoFixtureWith(t, noSyntaxGenerators(t))
	path := filepath.Join(f.root, "pkg", "x", "x.go")
	lines := strings.Split(f.source(t), "\n")
	var indented []string
	inB := false
	for _, line := range lines {
		isMarker := strings.HasPrefix(line, "// sedum:") || strings.HasPrefix(line, "// /sedum:")
		if strings.HasPrefix(line, "// sedum:setFunction") && strings.Contains(line, `"name":"B"`) {
			inB = true
			isMarker = true
		}
		if inB && isMarker {
			line = "    " + line
		}
		if strings.HasPrefix(line, "    // /sedum:") {
			inB = false
		}
		indented = append(indented, line)
	}
	before := strings.Join(indented, "\n")
	if before == f.source(t) {
		t.Fatal("the fixture did not indent any marker line")
	}
	if err := os.WriteFile(path, []byte(before), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := f.handover(t, hoFirst, "--region", "pkg/x/x.go:B")
	if err != nil {
		t.Fatalf("handover of an indented region: %v\n%s", err, out)
	}
	after := f.source(t)

	if got := f.owner(t, "func B()"); got != hoFirst {
		t.Errorf("B is owned by %s, want %s", got, hoFirst)
	}
	beforeLines, afterLines := strings.Split(before, "\n"), strings.Split(after, "\n")
	if len(beforeLines) != len(afterLines) {
		t.Fatalf("the line count changed from %d to %d:\n%s", len(beforeLines), len(afterLines), after)
	}
	changed := 0
	for i := range beforeLines {
		if beforeLines[i] == afterLines[i] {
			continue
		}
		changed++
		if !strings.HasPrefix(beforeLines[i], "    // sedum:") || !strings.HasPrefix(afterLines[i], "    // sedum:") || strings.HasPrefix(afterLines[i], "     ") {
			t.Errorf("line %d changed beyond the opening marker:\n  was %q\n  now %q", i+1, beforeLines[i], afterLines[i])
		}
	}
	if changed != 1 {
		t.Errorf("%d lines changed, want only the opening marker line:\n%s", changed, after)
	}
}
