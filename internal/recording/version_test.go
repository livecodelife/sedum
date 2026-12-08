package recording

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestVersionIsRelease0151(t *testing.T) {
	if Version != "0.15.1" {
		t.Errorf("Version = %q, want 0.15.1", Version)
	}
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(Version) {
		t.Errorf("Version %q is not a plain semver string", Version)
	}
}

func TestVersionChangelogHasRelease0151(t *testing.T) {
	raw, err := os.ReadFile("../../CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	log := string(raw)

	if regexp.MustCompile(`(?mi)^## Unreleased\b`).MatchString(log) {
		t.Errorf("CHANGELOG.md has a \"## Unreleased\" heading")
	}

	newIdx := regexp.MustCompile(`(?m)^## 0\.15\.1\s*$`).FindStringIndex(log)
	if newIdx == nil {
		t.Fatalf("CHANGELOG.md has no \"## 0.15.1\" heading")
	}
	oldIdx := regexp.MustCompile(`(?m)^## 0\.15\.0\s*$`).FindStringIndex(log)
	if oldIdx == nil {
		t.Fatalf("CHANGELOG.md has no \"## 0.15.0\" heading")
	}
	if newIdx[0] >= oldIdx[0] {
		t.Fatalf("\"## 0.15.1\" must appear above \"## 0.15.0\"")
	}

	// The 0.15.1 entry is the text between its heading and the next heading.
	entry := log[newIdx[1]:oldIdx[0]]
	if next := regexp.MustCompile(`(?m)^## `).FindStringIndex(entry); next != nil {
		entry = entry[:next[0]]
	}
	if !strings.Contains(entry, "`sedum markers handover`") {
		t.Errorf("0.15.1 entry does not mention `sedum markers handover`")
	}
	if !strings.Contains(strings.ToLower(entry), "indented region") {
		t.Errorf("0.15.1 entry does not mention indented regions")
	}
}
