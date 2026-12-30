package git

import (
	"os"
	"path/filepath"
	"strings"
)

// HooksDir returns the directory that git runs this repository's hooks from.
// custom is true if core.hooksPath points somewhere other than the default,
// in which case other repositories or tools may be using it too.
func (r *Repo) HooksDir() (dir string, custom bool, err error) {
	out, err := r.git("rev-parse", "--git-common-dir")
	if err != nil {
		return "", false, err
	}
	standard := filepath.Join(r.abs(out), "hooks")

	// This honours core.hooksPath, and shares hooks between linked worktrees.
	if out, err = r.git("rev-parse", "--git-path", "hooks"); err != nil {
		return "", false, err
	}
	dir = r.abs(out)
	return dir, !samePath(dir, standard), nil
}

// abs interprets a path printed by a command that ran at the top level.
func (r *Repo) abs(out []byte) string {
	path := filepath.FromSlash(strings.TrimRight(string(out), "\r\n"))
	if !filepath.IsAbs(path) {
		path = filepath.Join(r.Root, path)
	}
	return filepath.Clean(path)
}

func samePath(a, b string) bool {
	if a == b {
		return true
	}
	ai, errA := os.Stat(a)
	bi, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(ai, bi)
}
