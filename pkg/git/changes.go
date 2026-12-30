package git

import (
	"fmt"
	"slices"
	"strings"
)

// diffArgs lists names only, exactly as stored, and reports a rename as a
// deletion and an addition so that both locations count as changed.
var diffArgs = []string{"diff", "--name-only", "-z", "--no-renames"}

// StagedFiles lists files whose staged content differs from HEAD, relative to
// the top level. On an unborn branch that is every staged file.
func (r *Repo) StagedFiles() ([]string, error) {
	out, err := r.git(append(diffArgs, "--cached", "--")...)
	return splitNUL(out), err
}

// FilesSince lists tracked files in the working tree that differ from the
// point where HEAD branched off ref. When there is no such point, for example
// in a shallow clone, it compares with ref itself and returns a notice.
func (r *Repo) FilesSince(ref string) (files []string, notice string, err error) {
	if strings.HasPrefix(ref, "-") {
		return nil, "", fmt.Errorf("invalid base ref %q", ref)
	}
	out, err := r.git("rev-parse", "--verify", "--quiet", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return nil, "", fmt.Errorf("base ref %q does not name a commit", ref)
	}
	from := strings.TrimSpace(string(out))
	if out, err := r.git("merge-base", from, "HEAD"); err == nil {
		from = strings.TrimSpace(string(out))
	} else {
		notice = fmt.Sprintf("no common ancestor with %s (is this a shallow clone?); comparing with it directly", ref)
	}
	out, err = r.git(append(diffArgs, from, "--")...)
	return splitNUL(out), notice, err
}

// TrackedFiles lists every file in the index.
func (r *Repo) TrackedFiles() ([]string, error) {
	out, err := r.git("ls-files", "-z")
	// A file with merge conflicts is listed once per version.
	return slices.Compact(splitNUL(out)), err
}
