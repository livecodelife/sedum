package pipeline

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"github.com/livecodelife/sedum/internal/genpkg"
	"github.com/livecodelife/sedum/internal/inject"
	"github.com/livecodelife/sedum/internal/record"
	"github.com/livecodelife/sedum/internal/recording"
)

// HandoverConfig holds what a region handover reads. Regions are selectors of
// the form <file>:<name>.
type HandoverConfig struct {
	Generators string
	Records    string
	Output     string
	From       string
	To         string
	Regions    []string
	Variables  map[string]string
	DryRun     bool
}

// HandoverNote names one region a handover reported. Why is empty for a moved
// region and says why for an unchanged one.
type HandoverNote struct {
	Path    string
	Action  string
	Variant string
	Name    string
	Why     string
}

// HandoverReport holds what a handover did: the regions it moved, the regions
// the new record already owned, the files it rewrote and the record ids whose
// recordings it wrote.
type HandoverReport struct {
	Moved      []HandoverNote
	Unchanged  []HandoverNote
	Files      []string
	Recordings []string
}

// regionName is the name a selector uses for a region: the id's name, or its
// receiver and name joined by a dot, or its import path.
func regionNames(m inject.Marker) []string {
	var out []string
	if n, ok := m.Kwargs["name"].(string); ok {
		out = append(out, n)
		if r, ok := m.Kwargs["receiver"].(string); ok && r != "" {
			out = append(out, r+"."+n)
		}
	}
	if p, ok := m.Kwargs["path"].(string); ok {
		out = append(out, p)
	}
	return out
}

// handoverMove is one region to move, with the file it sits in.
type handoverMove struct {
	path    string
	pkg     *genpkg.Package
	region  inject.Region
	name    string
	content string
}

// handoverSelect resolves each --region selector to the one region it names and
// checks it may move: a v2 region owned by the old record, with an intact body,
// in a file the new record authorizes and does not forbid. A region the new
// record already owns is reported as unchanged and not moved. Any other
// problem refuses the whole handover.
func handoverSelect(cfg HandoverConfig, packages *genpkg.Set, owners map[string]inject.Owner, to *record.Record, fromID string) ([]handoverMove, *HandoverReport, error) {
	report := &HandoverReport{}
	var moves []handoverMove
	for _, sel := range cfg.Regions {
		file, name, err := parseHandoverSelector(sel)
		if err != nil {
			return nil, nil, err
		}
		data, err := os.ReadFile(filepath.Join(cfg.Output, filepath.FromSlash(file)))
		if err != nil {
			return nil, nil, fmt.Errorf("region %s: %w", sel, err)
		}
		candidates := packages.ForExtension(strings.ToLower(path.Ext(file)))
		if len(candidates) == 0 {
			return nil, nil, fmt.Errorf("region %s: no generator package claims the file", sel)
		}
		pkg := packageDeclaringActions(packages, file, string(data), candidates[0])
		regions, err := inject.FindRegions(pkg.Comment(), string(data))
		if err != nil {
			return nil, nil, fmt.Errorf("file %s: %w", file, err)
		}
		var matched []inject.Region
		for _, r := range regions {
			if r.Marker.Foreign || r.Marker.Version != 2 {
				continue
			}
			for _, n := range regionNames(r.Marker) {
				if n == name {
					matched = append(matched, r)
					break
				}
			}
		}
		if len(matched) == 0 {
			return nil, nil, fmt.Errorf("region %s: no v2 region of that name in the file", sel)
		}
		if len(matched) > 1 {
			return nil, nil, fmt.Errorf("region %s: %d regions have that name; name the receiver too", sel, len(matched))
		}
		note, move, err := checkHandoverMove(sel, file, pkg, matched[0], owners, to, fromID, cfg.From)
		if err != nil {
			return nil, nil, err
		}
		if !move {
			report.Unchanged = append(report.Unchanged, note)
			continue
		}
		moves = append(moves, handoverMove{path: file, pkg: pkg, region: matched[0], name: name, content: string(data)})
		report.Moved = append(report.Moved, note)
	}
	return moves, report, nil
}

// parseHandoverSelector splits a <file>:<name> selector into the cleaned,
// slash-separated file and the name, and refuses a selector with no colon or
// an empty side.
func parseHandoverSelector(sel string) (file, name string, err error) {
	file, name, found := strings.Cut(sel, ":")
	if !found || file == "" || name == "" {
		return "", "", fmt.Errorf("region %q is not <file>:<name>", sel)
	}
	return path.Clean(filepath.ToSlash(file)), name, nil
}

// checkHandoverMove decides whether one matched region moves. A region the new
// record already owns is reported with the reason and not moved. Otherwise the
// region must be owned by the old record, have an intact body, and sit in a file
// the new record authorizes and does not forbid.
func checkHandoverMove(sel, file string, pkg *genpkg.Package, r inject.Region, owners map[string]inject.Owner, to *record.Record, fromID, fromRaw string) (HandoverNote, bool, error) {
	toID := to.ID
	note := HandoverNote{Path: file, Action: r.Marker.Action, Variant: r.Marker.Variant}
	if _, name, err := parseHandoverSelector(sel); err == nil {
		note.Name = name
	}
	owner := inject.Canonical(owners, r.Marker.Record)
	if owner == toID {
		note.Why = "already owned by " + toID
		return note, false, nil
	}
	if owner != fromID {
		return note, false, fmt.Errorf("region %s is owned by %s, not %s", sel, r.Marker.Record, fromRaw)
	}
	if (inject.OwnedRegion{Path: file, Package: pkg, Region: r}).BodyState() != inject.BodyIntact {
		return note, false, fmt.Errorf("region %s: its text does not match its body hash", sel)
	}
	if !to.Authorizes(file) {
		return note, false, fmt.Errorf("region %s: record %s does not authorize %s", sel, toID, file)
	}
	if entry, forbidden := to.Forbids(file); forbidden {
		return note, false, fmt.Errorf("region %s: record %s forbids %s through %s", sel, toID, file, entry)
	}
	return note, true, nil
}

// Handover moves the ownership of named regions from one record to another
// (prov-2026-handover). It calls no model and changes no region's text: it
// rewrites the record and gen of each region's marker, and moves the region's
// entry and invocation from the old record's recording to the new one's. It
// refuses, writing nothing, unless a replay of the resulting recordings
// reproduces every touched file byte for byte.
func Handover(cfg HandoverConfig) (*HandoverReport, error) {
	if cfg.From == "" || cfg.To == "" {
		return nil, errors.New("handover needs --from and --to")
	}
	if cfg.From == cfg.To {
		return nil, errors.New("--from and --to name the same record")
	}
	if len(cfg.Regions) == 0 {
		return nil, errors.New("handover needs at least one --region")
	}

	packages, findings, err := genpkg.Load(cfg.Generators, genpkg.Options{})
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, f := range findings {
		if f.Kind == genpkg.KindError {
			lines = append(lines, "  "+f.String())
		}
	}
	if len(lines) > 0 {
		return nil, fmt.Errorf("generator packages did not load:\n%s", strings.Join(lines, "\n"))
	}
	records, _, err := record.Load(cfg.Records, record.Options{})
	if err != nil {
		return nil, err
	}
	owners := ownersOf(records)
	to, ok := records.Lookup(cfg.To)
	if !ok {
		return nil, fmt.Errorf("record %s is not in the records directory or is deprecated", cfg.To)
	}
	toID := to.ID
	fromID := inject.Canonical(owners, cfg.From)
	toGen := to.Gen

	moves, report, err := handoverSelect(cfg, packages, owners, to, fromID)
	if err != nil {
		return nil, err
	}
	if len(moves) == 0 {
		return report, nil
	}

	dir := filepath.Join(cfg.Output, ".sedum", "recordings")
	fromRec, err := recording.ReadRecord(dir, fromID)
	if err != nil {
		return nil, fmt.Errorf("the recording of %s: %w", fromID, err)
	}
	var toRec recording.Recording
	switch got, err := recording.ReadRecord(dir, toID); {
	case err == nil:
		toRec = got
	case errors.Is(err, fs.ErrNotExist):
		toRec = recording.Recording{
			SedumVersion: recording.Version,
			Packages:     map[string]recording.Package{},
			Variables:    fromRec.Variables,
			Records:      []recording.Record{{RecordID: toID, CreatedAt: to.CreatedAt}},
		}
	default:
		return nil, err
	}
	from, dest := &fromRec.Records[0], &toRec.Records[0]
	dest.Gen = toGen
	if dest.CreatedAt == "" {
		dest.CreatedAt = to.CreatedAt
	}

	// Moves are taken in file order, so the invocations land in the new
	// recording in the order their regions sit in the tree.
	sort.SliceStable(moves, func(i, j int) bool {
		if moves[i].path != moves[j].path {
			return moves[i].path < moves[j].path
		}
		return moves[i].region.Start < moves[j].region.Start
	})
	for _, m := range moves {
		if err := moveRecordingEntry(from, dest, &fromRec, &toRec, m); err != nil {
			return nil, err
		}
	}

	rewritten, err := rewriteHandoverMarkers(moves, toID, toGen)
	if err != nil {
		return nil, err
	}

	if err := verifyHandover(cfg, rewritten, fromRec, toRec); err != nil {
		return nil, err
	}

	var files []string
	for p := range rewritten {
		files = append(files, p)
	}
	sort.Strings(files)
	report.Files = files
	report.Recordings = []string{fromID, toID}
	if cfg.DryRun {
		return report, nil
	}

	if err := writeHandover(cfg.Output, files, rewritten, fromRec, toRec); err != nil {
		return nil, err
	}
	return report, nil
}

// rewriteHandoverMarkers returns each touched file's text with the opening
// marker of every moved region naming the new record and its gen. The moves are
// in file order and are edited from the last to the first, so the offsets of the
// earlier regions of a file stay valid.
func rewriteHandoverMarkers(moves []handoverMove, toID, toGen string) (map[string]string, error) {
	rewritten := map[string]string{}
	for i := len(moves) - 1; i >= 0; i-- {
		m := moves[i]
		content, ok := rewritten[m.path]
		if !ok {
			content = m.content
		}
		next := m.region.Marker
		next.Record = toID
		next.Gen = toGen
		open, err := next.Open(m.pkg.Comment())
		if err != nil {
			return nil, fmt.Errorf("region %s:%s: %w", m.path, m.name, err)
		}
		indent, end, ending := splitOpeningLine(content, m.region.Start)
		rewritten[m.path] = content[:m.region.Start] + indent + open + ending + content[end+len(ending):]
	}
	return rewritten, nil
}

// writeHandover writes the rewritten files and the two recordings. Every file is
// staged beside the file it replaces before anything is changed, so a file that
// cannot be replaced stops the handover with the tree as it was.
func writeHandover(output string, files []string, rewritten map[string]string, fromRec, toRec recording.Recording) error {
	dir := filepath.Join(output, ".sedum", "recordings")
	staged := make([]string, 0, len(files))
	discard := func() {
		for _, tmp := range staged {
			_ = os.Remove(tmp)
		}
	}
	for _, p := range files {
		full := filepath.Join(output, filepath.FromSlash(p))
		info, err := os.Stat(full)
		if err != nil {
			discard()
			return err
		}
		tmp, err := stageFile(full, rewritten[p], info.Mode().Perm())
		if err != nil {
			discard()
			return err
		}
		staged = append(staged, tmp)
	}
	for _, rec := range []recording.Recording{fromRec, toRec} {
		if err := recording.WriteRecords(dir, rec); err != nil {
			discard()
			return err
		}
	}
	for i, p := range files {
		if err := os.Rename(staged[i], filepath.Join(output, filepath.FromSlash(p))); err != nil {
			discard()
			return err
		}
	}
	return nil
}

// moveRecordingEntry moves the recording entry and the invocation of one
// region from the old record to the new one. It refuses when the old
// recording has no entry for the region, when the entry's hashes differ from
// the marker's, or when the invocation that produced the region is not
// exactly one.
func moveRecordingEntry(from, dest *recording.Record, fromRec, toRec *recording.Recording, m handoverMove) error {
	mk := m.region.Marker
	key := recording.RegionKey(m.path, mk.Action, mk.Variant, mk.Kwargs)
	at := -1
	for i, e := range from.Regions {
		if recording.RegionKey(e.Path, e.Action, e.Variant, e.ID) == key {
			at = i
			break
		}
	}
	if at < 0 {
		return fmt.Errorf("region %s:%s: the recording of %s has no entry for it", m.path, m.name, from.RecordID)
	}
	entry := from.Regions[at]
	if entry.KwargsHash != mk.KwargsHash || entry.Body != m.region.BodyHash {
		return fmt.Errorf("region %s:%s: the recording of %s holds different hashes than the marker", m.path, m.name, from.RecordID)
	}

	hit, phase := -1, -1
	for pi, p := range from.Phases {
		for ii, inv := range p.Invocations {
			if inv.Action != entry.Action || !kwargsCover(inv.Kwargs, entry.Kwargs) {
				continue
			}
			if hit >= 0 {
				return fmt.Errorf("region %s:%s: more than one invocation in the recording of %s produces it", m.path, m.name, from.RecordID)
			}
			hit, phase = ii, pi
		}
	}
	if hit < 0 {
		return fmt.Errorf("region %s:%s: the recording of %s has no invocation that produces it", m.path, m.name, from.RecordID)
	}
	inv := from.Phases[phase].Invocations[hit]
	from.Phases[phase].Invocations = append(append([]recording.Invocation(nil), from.Phases[phase].Invocations[:hit]...), from.Phases[phase].Invocations[hit+1:]...)
	from.Regions = append(append([]recording.Region(nil), from.Regions[:at]...), from.Regions[at+1:]...)

	if len(dest.Phases) == 0 {
		dest.Phases = []recording.Phase{{Name: recording.DefaultPhase}}
	}
	dest.Phases[0].Invocations = append(dest.Phases[0].Invocations, inv)
	dest.Regions = append(dest.Regions, entry)

	hasFile := false
	for _, f := range dest.Files {
		hasFile = hasFile || f.Path == m.path
	}
	if !hasFile {
		for _, f := range from.Files {
			if f.Path == m.path {
				dest.Files = append(dest.Files, f)
				if p, ok := fromRec.Packages[f.Package]; ok {
					toRec.Packages[f.Package] = p
				}
			}
		}
	}
	return nil
}

// kwargsCover reports whether every kwarg a region entry holds has the same
// value on the invocation: the invocation may carry kwargs the entry does not.
func kwargsCover(invocation, entry map[string]any) bool {
	for k, v := range entry {
		got, ok := invocation[k]
		if !ok || !reflect.DeepEqual(got, v) {
			return false
		}
	}
	return len(entry) > 0
}

// verifyHandover replays the two resulting recordings over a copy of every
// file they name and refuses unless each touched file comes out byte for byte
// as the handover would write it.
func verifyHandover(cfg HandoverConfig, rewritten map[string]string, recs ...recording.Recording) error {
	tmp, err := os.MkdirTemp("", "sedum-handover-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	merged := recording.Recording{Packages: map[string]recording.Package{}, Variables: recs[0].Variables, SedumVersion: recs[0].SedumVersion}
	expected := map[string]string{}
	for _, rec := range recs {
		for n, p := range rec.Packages {
			merged.Packages[n] = p
		}
		merged.Records = append(merged.Records, rec.Records...)
		for _, r := range rec.Records {
			for _, f := range r.Files {
				if _, done := expected[f.Path]; done {
					continue
				}
				data, err := os.ReadFile(filepath.Join(cfg.Output, filepath.FromSlash(f.Path)))
				if err != nil {
					continue
				}
				text := string(data)
				if next, ok := rewritten[f.Path]; ok {
					text = next
				}
				expected[f.Path] = text
				dst := filepath.Join(tmp, filepath.FromSlash(f.Path))
				if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
					return err
				}
				if err := os.WriteFile(dst, []byte(text), 0o644); err != nil {
					return err
				}
			}
		}
	}
	for p := range rewritten {
		if _, ok := expected[p]; !ok {
			return fmt.Errorf("file %s is named by neither recording", p)
		}
	}

	if _, err := Replay(merged, ReplayConfig{
		Generators: cfg.Generators,
		Output:     tmp,
		Records:    cfg.Records,
		Variables:  cfg.Variables,
	}); err != nil {
		return fmt.Errorf("the replay that checks the handover failed: %w", err)
	}
	var diff []string
	for p, want := range expected {
		got, err := os.ReadFile(filepath.Join(tmp, filepath.FromSlash(p)))
		if err != nil || string(got) != want {
			diff = append(diff, p)
		}
	}
	if len(diff) > 0 {
		sort.Strings(diff)
		return fmt.Errorf("a replay of the recordings after the handover would change %s; nothing was written", strings.Join(diff, ", "))
	}
	return nil
}
