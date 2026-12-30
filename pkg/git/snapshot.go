package git

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Snapshot is a copy of the staged content in a directory of its own. Making,
// using and removing it never writes to the repository or its working tree.
type Snapshot struct {
	Dir   string
	repo  *Repo
	links []string
}

// Snapshot exports the index into dir, which must not exist yet. It fails
// rather than leave anything out, because a check of a partial copy could
// pass wrongly.
func (r *Repo) Snapshot(dir string) (*Snapshot, error) {
	index, err := r.indexFile()
	if err != nil {
		return nil, err
	}
	// Git treats a missing index as an empty one.
	if _, err := os.Stat(index); err != nil {
		return nil, fmt.Errorf("no index to export: %w", err)
	}
	gitDir, err := r.git("rev-parse", "--absolute-git-dir")
	if err != nil {
		return nil, err
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Snapshot{Dir: dir, repo: r}

	// The index path must be absolute, as the command has another top level.
	// With --work-tree, unlike --prefix, attributes come from staged files.
	env := append(without(os.Environ(), "GIT_INDEX_FILE", "GIT_WORK_TREE", "GIT_PREFIX"), "GIT_INDEX_FILE="+index)
	if _, err := git(dir, env, "--git-dir="+r.abs(gitDir), "--work-tree="+dir, "checkout-index", "--all"); err != nil {
		return s, err
	}
	return s, s.check()
}

func (s *Snapshot) check() error {
	entries, err := s.repo.entries()
	if err != nil {
		return err
	}
	inIndex := make(map[string]bool, len(entries))
	for _, e := range entries {
		inIndex[e.name] = true
		if e.submodule || e.outsideSparse {
			continue
		}
		if _, err := os.Lstat(s.path(e.name)); err != nil {
			return fmt.Errorf("staged file was not exported (is it in conflict?): %w", err)
		}
	}
	// Changes are found independently of the export; both must agree.
	out, err := s.repo.git(append(diffArgs, "--cached", "--diff-filter=d", "--")...)
	if err != nil {
		return err
	}
	for _, name := range splitNUL(out) {
		if !inIndex[name] {
			return fmt.Errorf("staged change to %q was not exported", name)
		}
	}

	ita, err := s.repo.intentToAdd()
	if err != nil {
		return err
	}
	for _, name := range ita {
		if err := os.Remove(s.path(name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (s *Snapshot) path(name string) string {
	return filepath.Join(s.Dir, filepath.FromSlash(name))
}

// Link makes an untracked path of the working tree available in the snapshot.
// It reports false if there is no such path.
func (s *Snapshot) Link(name string) (bool, error) {
	source := filepath.Join(s.repo.Root, filepath.FromSlash(name))
	if _, err := os.Stat(source); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	tracked, err := s.repo.entries("--", name)
	if err != nil {
		return false, err
	}
	if len(tracked) > 0 {
		return false, fmt.Errorf("%q contains tracked files, whose staged content would be hidden", name)
	}

	// Create parents one at a time: following a tracked symlink here could
	// lead out of the snapshot and into the user's files.
	parts := strings.Split(filepath.ToSlash(filepath.Clean(name)), "/")
	target := s.Dir
	for _, part := range parts[:len(parts)-1] {
		target = filepath.Join(target, part)
		info, err := os.Lstat(target)
		if errors.Is(err, fs.ErrNotExist) {
			err = os.Mkdir(target, 0o700)
		} else if err == nil && !info.IsDir() {
			err = fmt.Errorf("%q is reached through %q, which is not a directory", name, part)
		}
		if err != nil {
			return false, err
		}
	}
	target = filepath.Join(target, parts[len(parts)-1])
	if err := createLink(source, target); err != nil {
		return false, err
	}
	s.links = append(s.links, target)
	return true, nil
}

// LeadsBack finds places where a linked dependency refers to the working tree
// again, as workspaces and editable installs do. It returns the paths, below
// the top level, that tasks would see there instead of in the snapshot. It
// covers common layouts and cannot be exhaustive.
func (s *Snapshot) LeadsBack(name string) []string {
	root, err := filepath.EvalSymlinks(s.repo.Root)
	if err != nil {
		return nil
	}
	linked := filepath.Join(root, filepath.FromSlash(name))
	var found []string
	add := func(path string) {
		if below(root, path) && !below(linked, path) {
			if rel, err := filepath.Rel(root, path); err == nil {
				found = append(found, filepath.ToSlash(rel))
			}
		}
	}

	for _, pattern := range []string{"*", "@*/*"} {
		matches, _ := filepath.Glob(filepath.Join(escapeGlob(linked), filepath.FromSlash(pattern)))
		for _, m := range matches {
			info, err := os.Lstat(m)
			if err != nil || info.IsDir() || info.Mode().IsRegular() {
				continue
			}
			// EvalSymlinks leaves junctions, which npm uses on Windows, alone.
			if info.Mode()&fs.ModeSymlink == 0 {
				if m, err = os.Readlink(m); err != nil {
					continue
				}
			}
			if resolved, err := filepath.EvalSymlinks(m); err == nil {
				add(resolved)
			}
		}
	}
	for _, pattern := range []string{"lib/*/site-packages/*.pth", "Lib/site-packages/*.pth"} {
		matches, _ := filepath.Glob(filepath.Join(escapeGlob(linked), filepath.FromSlash(pattern)))
		for _, m := range matches {
			content, _ := os.ReadFile(m)
			for line := range strings.Lines(string(content)) {
				if line = strings.TrimSpace(line); filepath.IsAbs(line) {
					if resolved, err := filepath.EvalSymlinks(line); err == nil {
						add(resolved)
					}
				}
			}
		}
	}
	return found
}

func escapeGlob(path string) string {
	if filepath.Separator == '\\' {
		return path // Windows globs have no escapes
	}
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`).Replace(path)
}

func below(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && filepath.IsLocal(rel)
}

// Remove deletes the snapshot but nothing that its links lead to.
func (s *Snapshot) Remove() error {
	for _, link := range s.links {
		// Only the link itself; if a task replaced it, RemoveAll has it.
		if info, err := os.Lstat(link); err == nil && !info.IsDir() {
			_ = os.Remove(link)
		}
	}
	if os.RemoveAll(s.Dir) == nil {
		return nil
	}
	// Tools such as Go's module cache leave read-only directories behind.
	// WalkDir does not follow symlinks, and only real directories change.
	_ = filepath.WalkDir(s.Dir, func(path string, d fs.DirEntry, err error) error {
		if d != nil && d.IsDir() {
			_ = os.Chmod(path, 0o700)
		}
		return nil
	})
	return os.RemoveAll(s.Dir)
}
