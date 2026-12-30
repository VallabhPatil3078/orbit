package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/VallabhPatil3078/orbit/pkg/config"
	"github.com/VallabhPatil3078/orbit/pkg/git"
	"github.com/VallabhPatil3078/orbit/pkg/runner"

	"github.com/spf13/cobra"
)

const (
	defaultTimeout = 10 * time.Minute
	gracePeriod    = 5 * time.Second
)

type runOptions struct {
	all   bool
	base  string
	quiet bool
	tasks []string // empty means all
}

func newRunCmd() *cobra.Command {
	var opts runOptions
	c := &cobra.Command{
		Use:   "run [task...]",
		Short: "Executes the DAG pipeline",
		Long: `Parses orbit.yaml, builds the DAG, and executes the tasks concurrently.

Without arguments, tasks whose files have not changed are skipped. Naming tasks
runs exactly those and everything they depend on, whatever has changed.`,
		RunE: func(_ *cobra.Command, args []string) error {
			if len(args) > 0 && opts.base != "" {
				return errors.New("--base chooses tasks by their files and cannot be combined with task names")
			}
			opts.tasks = args
			return run(opts)
		},
	}
	c.Flags().BoolVar(&opts.all, "all", false, "Force run all tasks regardless of path filters")
	c.Flags().StringVar(&opts.base, "base", "", "Run tasks for files changed since branching off this ref (e.g. main) instead of staged files")
	c.Flags().BoolVarP(&opts.quiet, "quiet", "q", false, "Print only failed tasks and the final status")
	return c
}

func run(opts runOptions) (err error) {
	start := time.Now()
	ctx, sig := watchSignals()

	repo, configPath, repoErr, err := locate()
	if errors.Is(err, config.ErrNotFound) {
		return fmt.Errorf("%w\nIf this is a commit on a branch that does not use Orbit, bypass the hook with: git commit --no-verify", err)
	} else if err != nil {
		return err
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		return err
	}
	p, err := loadPipeline(data)
	if err != nil {
		return err
	}
	for _, u := range p.cfg.Unknown {
		warn("%s: %s", config.FileName, u)
	}

	if len(opts.tasks) > 0 {
		if err := p.only(opts.tasks); err != nil {
			return err
		}
	}

	var rep runner.Reporter = &runner.TextReporter{}
	if opts.quiet {
		rep = &runner.QuietReporter{}
	}
	rep.PipelineStarted()

	files, skip, err := selectWork(repo, repoErr, p, opts)
	if err != nil {
		return err
	}

	tmp, err := os.MkdirTemp("", "orbit-run-")
	if err != nil {
		return err
	}
	defer func() {
		if err := os.RemoveAll(tmp); err != nil {
			warn("could not remove temporary files: %v", err)
		}
	}()
	var taskEnv map[string][]string
	if repo != nil {
		if taskEnv, err = runner.WriteFileLists(tmp, repo.Root, p.tiers, skip, files); err != nil {
			return err
		}
	}

	err = runner.Execute(ctx, p.tiers, runner.Options{
		Dir:      filepath.Dir(configPath),
		Skip:     skip,
		Timeout:  defaultTimeout,
		Grace:    gracePeriod,
		Force:    sig.force,
		TaskEnv:  taskEnv,
		Reporter: rep,
	})
	rep.PipelineFinished(err == nil, time.Since(start))
	switch {
	case err == nil:
		return nil
	case errors.Is(err, runner.ErrInterrupted):
		return &exitError{code: sig.exitCode()}
	case errors.Is(err, runner.ErrTaskTimeout):
		return &exitError{code: exitTimeout}
	default:
		return &exitError{code: exitTask}
	}
}

// selectWork decides which files a run is about and which tasks have nothing
// to do with them. When everything is to run, the files are all tracked ones.
func selectWork(repo *git.Repo, repoErr error, p *pipeline, opts runOptions) (files []string, skip map[string]bool, err error) {
	everything := opts.all || len(opts.tasks) > 0
	if repo == nil {
		if everything {
			return nil, nil, nil
		}
		return nil, nil, fmt.Errorf("could not get changed files (run with --all to force): %w", repoErr)
	}
	if !everything {
		files, err = changedFiles(repo, opts.base)
		if err != nil {
			return nil, nil, fmt.Errorf("could not get changed files (run with --all to force): %w", err)
		}
		if len(files) > 0 || opts.base != "" {
			skip, err = runner.Skips(p.tiers, files)
			return files, skip, err
		}
		warn("No staged changes detected — running all tasks as a fallback.")
	}
	files, err = repo.TrackedFiles()
	return files, nil, err
}

func changedFiles(repo *git.Repo, base string) ([]string, error) {
	if base == "" {
		return repo.StagedFiles()
	}
	files, notice, err := repo.FilesSince(base)
	if notice != "" {
		warn("%s", notice)
	}
	return files, err
}
