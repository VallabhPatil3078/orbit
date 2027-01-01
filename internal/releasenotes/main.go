// Command releasenotes prints the notes for a release, taken from the
// changelog. The release workflow runs it from the top of the repository:
//
//	go run ./internal/releasenotes v1.2.3
package main

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
)

const repoURL = "https://github.com/VallabhPatil3078/orbit"

func main() {
	if len(os.Args) != 2 {
		fail(errors.New("usage: releasenotes <tag>"))
	}
	changelog, err := os.ReadFile("CHANGELOG.md")
	if err != nil {
		fail(err)
	}
	out, err := notes(string(changelog), os.Args[1])
	if err != nil {
		fail(err)
	}
	fmt.Print(out)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "releasenotes:", err)
	os.Exit(1)
}

var (
	tagPattern   = regexp.MustCompile(`^v(\d+\.\d+\.\d+)(-[0-9A-Za-z.-]+)?$`)
	heading      = regexp.MustCompile(`(?m)^## \[([^\]]+)\].*$`)
	linkTargets  = regexp.MustCompile(`(?m)^\[[^\]]+\]: .*$`)
	relativeLink = regexp.MustCompile(`\]\(([A-Za-z0-9_./-]+(?:#[^)]*)?)\)`)
)

// notes returns the entries for a tag. A pre-release uses those of the version
// it leads up to or, if that has none yet, the unreleased ones.
func notes(changelog, tag string) (string, error) {
	m := tagPattern.FindStringSubmatch(tag)
	if m == nil {
		return "", fmt.Errorf("%q is not a version tag such as v1.2.3", tag)
	}
	version, prerelease := m[1], m[2] != ""

	entries, previous, found := section(changelog, version)
	if !found && prerelease {
		entries, previous, found = section(changelog, "Unreleased")
	}
	if !found {
		return "", fmt.Errorf("CHANGELOG.md has no section for %s", version)
	}
	if entries == "" {
		return "", fmt.Errorf("the section for %s in CHANGELOG.md is empty", tag)
	}

	blob := repoURL + "/blob/" + tag + "/"
	// Relative links work in the repository but not on the release page.
	entries = relativeLink.ReplaceAllString(entries, "]("+blob+"$1)")

	var b strings.Builder
	fmt.Fprintf(&b, "```bash\ngo install github.com/VallabhPatil3078/orbit@%s\n```\n\n", tag)
	fmt.Fprintf(&b, "Or download a binary below. To check a download, see [Verifying a download](%sREADME.md#verifying-a-download).\n\n", blob)
	b.WriteString(entries + "\n")
	if previous != "" {
		fmt.Fprintf(&b, "\n**All commits:** %s/compare/v%s...%s\n", repoURL, previous, tag)
	}
	return b.String(), nil
}

// section returns the text below a version's heading, and the name of the
// version listed after it.
func section(changelog, name string) (text, previous string, found bool) {
	headings := heading.FindAllStringSubmatchIndex(changelog, -1)
	for i, h := range headings {
		if changelog[h[2]:h[3]] != name {
			continue
		}
		end := len(changelog)
		if i+1 < len(headings) {
			next := headings[i+1]
			end, previous = next[0], changelog[next[2]:next[3]]
		}
		text = linkTargets.ReplaceAllString(changelog[h[1]:end], "")
		return strings.TrimSpace(text), previous, true
	}
	return "", "", false
}
