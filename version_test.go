package evide

import (
	"os"
	"regexp"
	"testing"
)

// Version is the newest entry of CHANGELOG.md: the mirror tags v<Version>
// when that entry reaches main, and the release notes are that entry.
func TestVersionMatchesChangelog(t *testing.T) {
	raw, err := os.ReadFile("CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^## (\d+\.\d+\.\d+)\b`).FindSubmatch(raw)
	if m == nil {
		t.Fatal("CHANGELOG.md has no ## x.y.z entry")
	}
	if string(m[1]) != Version {
		t.Fatalf("Version %s, newest CHANGELOG entry %s", Version, m[1])
	}
}
