package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/VallabhPatil3078/orbit/pkg/config"
	"github.com/VallabhPatil3078/orbit/pkg/git"
	"github.com/VallabhPatil3078/orbit/pkg/runner"
)

// envRepoRoot tells tasks where the real working tree is.
const envRepoRoot = "ORBIT_REPO_ROOT"

// chooseConfig returns the configuration to use and whether to run against
// staged files.
//
// The staged configuration has the first say, so that an edit which is not
// part of the commit cannot weaken how the commit is checked.
func chooseConfig(repo *git.Repo, repoErr error, configPath string, opts runOptions) (data []byte, staged bool, err error) {
	onDisk, err := os.ReadFile(configPath)
	if err != nil {
		return nil, false, err
	}
	if repo == nil {
		if opts.against == config.Staged {
			return nil, false, repoErr
		}
		return onDisk, false, nil
	}
	if opts.base != "" || opts.against == config.WorkingTree {
		return onDisk, false, nil
	}

	dir, err := repo.Rel(filepath.Dir(configPath))
	if err != nil {
		return nil, false, err
	}
	inIndex, tracked, err := repo.StagedContent(path.Join(dir, config.FileName))
	if err != nil {
		return nil, false, err
	}

	staged = opts.against == config.Staged
	if !staged && tracked {
		if staged, err = asksForStaged(inIndex); err != nil {
			return nil, false, fmt.Errorf("the staged %s is invalid: %w", config.FileName, err)
		}
	}
	if !staged {
		// Any problem with this copy is reported when it is loaded.
		staged, _ = asksForStaged(onDisk)
	}
	if !staged {
		return onDisk, false, nil
	}

	if ok, err := repo.HasIndex(); err != nil {
		return nil, false, err
	} else if !ok {
		warn("Nothing has been staged yet, so this checks the files on disk.")
		return onDisk, false, nil
	}
	if !tracked {
		warn("%s is not staged; using the copy on disk.", config.FileName)
		return onDisk, true, nil
	}
	if !bytes.Equal(normalizeEOL(onDisk), normalizeEOL(inIndex)) {
		warn("Using the staged %s, which differs from the copy on disk.", config.FileName)
	}
	return inIndex, true, nil
}

// asksForStaged returns an error only if the mode matters and is unclear.
func asksForStaged(data []byte) (bool, error) {
	cfg, err := config.Parse(data)
	if err != nil {
		if bytes.Contains(data, []byte("run_against")) {
			return false, err
		}
		return false, nil
	}
	if u, ok := cfg.MisspelledMode(); ok {
		return false, errors.New(u.String())
	}
	return cfg.RunAgainst == config.Staged, nil
}

func normalizeEOL(b []byte) []byte { return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")) }

// workspace is where the tasks of one run execute.
type workspace struct {
	dir      string              // the commands' current directory
	env      []string            // nil to inherit
	taskEnv  map[string][]string // additions for each task
	tmp      string
	snapshot *git.Snapshot
}

// prepare sets up the files and environment for the tasks. The workspace must
// be removed even if there is an error.
func prepare(repo *git.Repo, configPath string, p *pipeline, staged bool, skip map[string]bool, files []string) (*workspace, error) {
	ws := &workspace{dir: filepath.Dir(configPath)}
	if repo == nil {
		return ws, nil
	}
	idle := true
	for _, tier := range p.tiers {
		for _, n := range tier {
			idle = idle && skip[n.Name]
		}
	}
	if idle {
		return ws, nil // nothing to set up for
	}

	tmp, err := os.MkdirTemp("", "orbit-run-")
	if err != nil {
		return ws, err
	}
	ws.tmp = tmp
	if tmp, err = filepath.EvalSymlinks(tmp); err != nil {
		return ws, err
	}

	root := repo.Root
	ws.env = append(os.Environ(), envRepoRoot+"="+repo.Root)
	if staged {
		root = filepath.Join(tmp, "tree")
		if err := ws.export(repo, p, root); err != nil {
			return ws, fmt.Errorf("could not prepare the staged files: %w", err)
		}
	}
	ws.taskEnv, err = runner.WriteFileLists(tmp, root, p.tiers, skip, files)
	return ws, err
}

func (ws *workspace) export(repo *git.Repo, p *pipeline, dir string) error {
	rel, err := repo.Rel(ws.dir)
	if err != nil {
		return err
	}
	for name, task := range p.cfg.Tasks {
		if filepath.IsAbs(task.WorkingDir) {
			if _, err := repo.Rel(task.WorkingDir); err == nil {
				return fmt.Errorf("task %q has an absolute working_dir inside the repository, where it would see unstaged files; make it relative", name)
			}
		}
	}

	if ws.snapshot, err = repo.Snapshot(dir); err != nil {
		return err
	}
	ws.dir = filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(ws.dir, 0o700); err != nil {
		return err
	}

	for _, link := range p.cfg.LinkPaths {
		ok, err := ws.snapshot.Link(link)
		if err != nil {
			return fmt.Errorf("link_paths: %w", err)
		}
		if !ok {
			warn("link_paths: %s does not exist.", link)
			continue
		}
		warnLeadsBack(repo, link, ws.snapshot.LeadsBack(link))
	}

	// Git gives hooks variables that name the real repository. Any git
	// command in a task would then act on it, from the wrong directory.
	local, err := repo.LocalEnv()
	if err != nil {
		return err
	}
	ws.env = slices.DeleteFunc(ws.env, func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.Contains(local, name) || name == "GIT_CEILING_DIRECTORIES"
	})
	// Nor should git find some other repository above the temporary directory.
	ceiling := filepath.Dir(dir)
	if old := os.Getenv("GIT_CEILING_DIRECTORIES"); old != "" {
		ceiling += string(os.PathListSeparator) + old
	}
	ws.env = append(ws.env, "GIT_CEILING_DIRECTORIES="+ceiling)
	return nil
}

// remove deletes temporary files. Failing to is worth mentioning, but does
// not change the outcome of the run.
func (ws *workspace) remove() {
	if ws.tmp == "" {
		return
	}
	var err error
	if ws.snapshot != nil {
		err = ws.snapshot.Remove()
	}
	if err = errors.Join(err, os.RemoveAll(ws.tmp)); err != nil {
		warn("Could not remove temporary files in %s: %v", ws.tmp, err)
	}
}

// warnUnstaged points out how the files on disk, which are what tasks check,
// differ from what will be committed. These are courtesies, so an error in
// finding them out is not reported.
func warnUnstaged(repo *git.Repo, p *pipeline, skip map[string]bool, changed []string) {
	const advice = "Tasks check the files on disk. To check what is committed instead, set run_against: staged."
	var partial, forgotten []string
	if unstaged, err := repo.UnstagedFiles(); err == nil {
		for _, name := range unstaged {
			if slices.Contains(changed, name) {
				partial = append(partial, name)
			}
		}
	}
	if untracked, err := repo.UntrackedFiles(); err == nil {
		for _, name := range untracked {
			if matchesTask(p, skip, name, true) {
				forgotten = append(forgotten, name)
			}
		}
	}
	if len(partial) > 0 {
		warn("Staged files have further changes that are not staged: %s", abbreviate(partial))
	}
	if len(forgotten) > 0 {
		warn("Files that tasks check are not tracked by git: %s", abbreviate(forgotten))
	}
	if len(partial)+len(forgotten) > 0 {
		warn("%s", advice)
	}
}

// noteUnchecked names files whose latest content a run against staged files
// does not see, since a pass could be mistaken for approval of them.
func noteUnchecked(repo *git.Repo, p *pipeline, skip map[string]bool) {
	var names []string
	if unstaged, err := repo.UnstagedFiles(); err == nil {
		for _, name := range unstaged {
			if matchesTask(p, skip, name, false) {
				names = append(names, name)
			}
		}
	}
	if untracked, err := repo.UntrackedFiles(); err == nil {
		for _, name := range untracked {
			if matchesTask(p, skip, name, true) {
				names = append(names, name)
			}
		}
	}
	if len(names) > 0 {
		warn("Only staged content is checked. Not included: %s", abbreviate(names))
		warn("To check the files on disk, use: orbit run --against working_tree")
	}
}

// matchesTask reports whether any task that will run is interested in a file.
// A task without trigger paths matches any file at all, which says little about
// stray untracked files; onlyTriggers leaves such tasks out.
func matchesTask(p *pipeline, skip map[string]bool, file string, onlyTriggers bool) bool {
	for _, tier := range p.tiers {
		for _, n := range tier {
			if skip[n.Name] || onlyTriggers && len(n.TriggerPaths) == 0 {
				continue
			}
			if ok, err := runner.Matches(n, file); err == nil && ok {
				return true
			}
		}
	}
	return false
}

// warnLeadsBack reports dependencies that refer to files in the working tree,
// if those differ from what is staged.
func warnLeadsBack(repo *git.Repo, link string, targets []string) {
	for _, target := range targets {
		unstaged, err := repo.UnstagedFiles(target)
		if err != nil {
			continue
		}
		untracked, err := repo.UntrackedFiles(target)
		if err != nil {
			continue
		}
		if differing := slices.Concat(unstaged, untracked); len(differing) > 0 {
			warn("%s refers back to %s on disk, so tasks may see changes there that are not staged: %s", link, target, abbreviate(differing))
		}
	}
}

// hintUnlinked suggests a common reason for tasks to fail on staged files.
func hintUnlinked(repo *git.Repo, cfg *config.OrbitConfig) {
	dirs, err := repo.DependencyDirs()
	if err != nil {
		return
	}
	linked := make(map[string]bool)
	for _, link := range cfg.LinkPaths {
		linked[path.Clean(link)] = true
	}
	dirs = slices.DeleteFunc(dirs, func(dir string) bool { return linked[dir] })
	if len(dirs) > 0 {
		warn("Tasks ran on a copy of the staged files, without %s. If they need it, add it to link_paths.", abbreviate(dirs))
	}
}

func abbreviate(names []string) string {
	const most = 5
	if len(names) > most {
		return fmt.Sprintf("%s and %d more", strings.Join(names[:most], ", "), len(names)-most)
	}
	return strings.Join(names, ", ")
}
