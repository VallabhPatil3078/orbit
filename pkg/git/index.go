package git

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// Rel returns the slash-separated path of dir relative to the top level. It
// compares directories by identity, since their spelling can differ.
func (r *Repo) Rel(dir string) (string, error) {
	root, err := os.Stat(r.Root)
	if err != nil {
		return "", err
	}
	rel := "."
	for d := dir; ; d = filepath.Dir(d) {
		info, err := os.Stat(d)
		if err != nil {
			return "", err
		}
		if os.SameFile(info, root) {
			return rel, nil
		}
		if filepath.Dir(d) == d {
			return "", fmt.Errorf("%s is not inside %s", dir, r.Root)
		}
		rel = path.Join(filepath.Base(d), rel)
	}
}

// indexFile returns the absolute path of the index in use. During a commit
// that can be a temporary one, named relative to the top level.
func (r *Repo) indexFile() (string, error) {
	if name := os.Getenv("GIT_INDEX_FILE"); name != "" {
		return r.abs([]byte(name)), nil
	}
	out, err := r.git("rev-parse", "--git-path", "index")
	if err != nil {
		return "", err
	}
	return r.abs(out), nil
}

// HasIndex reports whether anything was ever staged.
func (r *Repo) HasIndex() (bool, error) {
	index, err := r.indexFile()
	if err != nil {
		return false, err
	}
	_, err = os.Stat(index)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// StagedContent returns a file as it is in the index. ok is false if it is
// not there.
func (r *Repo) StagedContent(name string) (content []byte, ok bool, err error) {
	entries, err := r.entries("--", name)
	if err != nil || len(entries) == 0 {
		return nil, false, err
	}
	if content, err = r.git("cat-file", "blob", ":0:"+name); err != nil {
		return nil, false, err
	}
	if len(content) == 0 {
		// Possibly only announced with git add --intent-to-add.
		ita, err := r.intentToAdd()
		if err != nil || slices.Contains(ita, name) {
			return nil, false, err
		}
	}
	return content, true, nil
}

type indexEntry struct {
	name          string
	submodule     bool
	outsideSparse bool
}

func (r *Repo) entries(args ...string) ([]indexEntry, error) {
	out, err := r.git(append([]string{"--literal-pathspecs", "ls-files", "-s", "-t", "-z"}, args...)...)
	if err != nil {
		return nil, err
	}
	var entries []indexEntry
	for _, line := range splitNUL(out) {
		// <tag> <mode> <object> <stage>\t<name>
		meta, name, ok := strings.Cut(line, "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 4 {
			return nil, fmt.Errorf("unexpected output from git ls-files: %q", line)
		}
		entries = append(entries, indexEntry{name, fields[1] == "160000", fields[0] == "S"})
	}
	return entries, nil
}

// intentToAdd lists files announced to git without content. The index holds
// an empty placeholder for them, and a commit leaves them out.
func (r *Repo) intentToAdd() ([]string, error) {
	out, err := r.git(append(diffArgs, "--diff-filter=A", "--")...)
	return splitNUL(out), err
}

// UnstagedFiles lists tracked files whose working tree content differs from
// the index, below the given paths or anywhere.
func (r *Repo) UnstagedFiles(below ...string) ([]string, error) {
	args := append([]string{"--literal-pathspecs"}, diffArgs...)
	out, err := r.git(append(append(args, "--"), below...)...)
	return splitNUL(out), err
}

// UntrackedFiles lists files that are neither tracked nor ignored.
func (r *Repo) UntrackedFiles(below ...string) ([]string, error) {
	out, err := r.git(append([]string{"--literal-pathspecs", "ls-files", "-o", "--exclude-standard", "-z", "--"}, below...)...)
	return splitNUL(out), err
}

// dependencyDirs are conventional names of directories that tools install
// into and that projects usually do not track.
var dependencyDirs = []string{"node_modules", ".venv", "venv", "vendor"}

// DependencyDirs lists untracked directories that tasks probably need.
func (r *Repo) DependencyDirs() ([]string, error) {
	out, err := r.git("ls-files", "-o", "--directory", "-z")
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, name := range splitNUL(out) {
		dir, isDir := strings.CutSuffix(name, "/")
		if isDir && slices.Contains(dependencyDirs, path.Base(dir)) {
			dirs = append(dirs, dir)
		}
	}
	return dirs, nil
}

// LocalEnv lists the variables that tie a process to a particular repository.
func (r *Repo) LocalEnv() ([]string, error) {
	out, err := r.git("rev-parse", "--local-env-vars")
	return strings.Fields(string(out)), err
}
