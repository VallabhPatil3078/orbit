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
}

func newRunCmd() *cobra.Command {
	var opts runOptions
	c := &cobra.Command{
		Use:   "run",
		Short: "Executes the DAG pipeline",
		Long:  `Parses orbit.yaml, builds the DAG, and executes the tasks concurrently.`,
		RunE: func(*cobra.Command, []string) error {
			return run(opts)
		},
	}
	c.Flags().BoolVar(&opts.all, "all", false, "Force run all tasks regardless of path filters")
	c.Flags().StringVar(&opts.base, "base", "", "Run tasks for files changed since branching off this ref (e.g. main) instead of staged files")
	c.Flags().BoolVarP(&opts.quiet, "quiet", "q", false, "Suppress non-essential task output")
	return c
}

func run(opts runOptions) error {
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

	var rep runner.Reporter = &runner.TextReporter{}
	if opts.quiet {
		rep = &runner.QuietReporter{}
	}
	rep.PipelineStarted()

	var skip map[string]bool
	if !opts.all {
		if repo == nil {
			return fmt.Errorf("could not get changed files (run with --all to force): %w", repoErr)
		}
		changed, err := changedFiles(repo, opts.base)
		if err != nil {
			return fmt.Errorf("could not get changed files (run with --all to force): %w", err)
		}
		if len(changed) == 0 && opts.base == "" {
			warn("No staged changes detected — running all tasks as a fallback.")
		} else if skip, err = runner.Skips(p.tiers, changed); err != nil {
			return err
		}
	}

	err = runner.Execute(ctx, p.tiers, runner.Options{
		Dir:      filepath.Dir(configPath),
		Skip:     skip,
		Timeout:  defaultTimeout,
		Grace:    gracePeriod,
		Force:    sig.force,
		Reporter: rep,
	})
	rep.PipelineFinished(err == nil)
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
