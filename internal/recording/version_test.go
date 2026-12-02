package recording

import (
	"regexp"
	"testing"
)

func TestVersionIsRelease0150(t *testing.T) {
	if Version != "0.15.0" {
		t.Errorf("Version = %q, want 0.15.0", Version)
	}
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(Version) {
		t.Errorf("Version %q is not a plain semver string", Version)
	}
}
