package main

import (
	"os"
	"strings"
	"testing"
)

const sample = `# Changelog

## [Unreleased]

### Added
- Upcoming.

## [1.1.0] - 2026-02-01

See [Upgrading](README.md#upgrading) and [a site](https://example.com).

### Fixed
- A bug.

## [1.0.0] - 2026-01-01

First release.

[Unreleased]: https://example.com/compare
[1.0.0]: https://example.com/1.0.0
`

func TestNotes(t *testing.T) {
	const blob = repoURL + "/blob/"
	tests := []struct {
		tag      string
		contains []string
		omits    []string
	}{
		{"v1.1.0", []string{
			"orbit@v1.1.0", "### Fixed\n- A bug.",
			"[Upgrading](" + blob + "v1.1.0/README.md#upgrading)", "[a site](https://example.com)",
			"/compare/v1.0.0...v1.1.0",
		}, []string{"Upcoming", "First release"}},
		{"v1.1.0-rc.1", []string{"orbit@v1.1.0-rc.1", "A bug", "/compare/v1.0.0...v1.1.0-rc.1"}, []string{"Upcoming"}},
		{"v1.2.0-rc.1", []string{"Upcoming", "/compare/v1.1.0...v1.2.0-rc.1"}, []string{"A bug"}},
		{"v1.0.0", []string{"First release."}, []string{"compare", "example.com/1.0.0"}},
	}
	for _, tc := range tests {
		got, err := notes(sample, tc.tag)
		if err != nil {
			t.Errorf("%s: %v", tc.tag, err)
		}
		for _, want := range tc.contains {
			if !strings.Contains(got, want) {
				t.Errorf("%s: no %q in:\n%s", tc.tag, want, got)
			}
		}
		for _, unwanted := range tc.omits {
			if strings.Contains(got, unwanted) {
				t.Errorf("%s: unexpected %q in:\n%s", tc.tag, unwanted, got)
			}
		}
	}
}

// Better no release than one without notes.
func TestNotes_Errors(t *testing.T) {
	for name, tc := range map[string]struct{ changelog, tag string }{
		"missing section": {sample, "v1.2.0"},
		"empty section":   {"## [1.2.0]\n\n## [1.1.0]\n- x\n", "v1.2.0"},
		"not a version":   {sample, "main"},
	} {
		if got, err := notes(tc.changelog, tc.tag); err == nil {
			t.Errorf("%s: no error, but:\n%s", name, got)
		}
	}
}

func TestNotes_RealChangelog(t *testing.T) {
	b, err := os.ReadFile("../../CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	got, err := notes(string(b), "v0.2.0")
	if err != nil || !strings.Contains(got, "run_against: staged") || !strings.Contains(got, "/compare/v0.1.2...v0.2.0") {
		t.Errorf("%v\n%s", err, got)
	}
}
