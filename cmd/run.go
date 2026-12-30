package cmd

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/VallabhPatil3078/orbit/pkg/config"
	"github.com/VallabhPatil3078/orbit/pkg/git"
	"github.com/VallabhPatil3078/orbit/pkg/graph"
	"github.com/VallabhPatil3078/orbit/pkg/runner"

	"github.com/spf13/cobra"
)

var (
	forceAll bool
	baseRef  string
	quiet    bool
)

var runCmd = &cobra.Command{
	Use:   "run",
	Short: "Executes the DAG pipeline",
	Long:  `Parses orbit.yaml, builds the DAG, and executes the tasks concurrently.`,
	Run: func(cmd *cobra.Command, args []string) {
		ctx, sig := watchSignals()

		var rep runner.Reporter = &runner.TextReporter{}
		if quiet {
			rep = &runner.QuietReporter{}
		}
		rep.PipelineStarted()

		// 0. Get changed files
		changedFiles, err := git.GetChangedFiles(baseRef)
		if err != nil && !forceAll {
			fmt.Printf("[!] Could not get changed files (run with --all to force): %v\n", err)
			os.Exit(1)
		}

		// 1. Parse config
		cfg, err := config.ParseConfig("orbit.yaml")
		if err != nil {
			fmt.Printf("[X] Failed to load orbit.yaml: %v\n", err)
			os.Exit(1) // Exit 1 for Config Error
		}

		// 2. Build DAG
		dag := graph.NewDAG()
		for name, taskCfg := range cfg.Tasks {
			if err := dag.AddNode(name, taskCfg.Command, taskCfg.WorkingDir, taskCfg.DependsOn, taskCfg.TriggerPaths, taskCfg.IgnorePaths, taskCfg.Timeout); err != nil {
				fmt.Printf("[X] Invalid config for task %q: %v\n", name, err)
				os.Exit(1)
			}
		}

		if err := dag.BuildEdges(); err != nil {
			fmt.Printf("[X] Invalid dependencies: %v\n", err)
			os.Exit(2) // Exit 2 for DAG Error
		}

		// 3. Topological Sort
		tiers, err := dag.TopologicalSort()
		if err != nil {
			fmt.Printf("[X] DAG Error: %v\n", err)
			os.Exit(2) // Exit 2 for DAG Error
		}

		// 4. Decide what is relevant
		if len(changedFiles) == 0 && baseRef == "" && !forceAll {
			fmt.Println("[!] No staged changes detected — running all tasks as a fallback.")
			forceAll = true
		}
		var skip map[string]bool
		if !forceAll {
			if skip, err = runner.Skips(tiers, changedFiles); err != nil {
				fmt.Printf("[X] Invalid config: %v\n", err)
				os.Exit(1)
			}
		}

		// 5. Execute Tiers
		err = runner.Execute(ctx, tiers, runner.Options{
			Skip:     skip,
			Timeout:  10 * time.Minute,
			Grace:    5 * time.Second,
			Force:    sig.force,
			Reporter: rep,
		})
		if err != nil {
			rep.PipelineFinished(false)
			switch {
			case errors.Is(err, runner.ErrInterrupted):
				os.Exit(sig.exitCode())
			case errors.Is(err, runner.ErrTaskTimeout):
				os.Exit(4) // Exit 4 for Timeout
			}
			os.Exit(3) // Exit 3 for Task Failure
		}

		rep.PipelineFinished(true)
	},
}

func init() {
	runCmd.Flags().BoolVar(&forceAll, "all", false, "Force run all tasks regardless of path filters")
	runCmd.Flags().StringVar(&baseRef, "base", "", "Base git ref to compare against (e.g. main) for path filters")
	runCmd.Flags().BoolVarP(&quiet, "quiet", "q", false, "Suppress non-essential task output")
	rootCmd.AddCommand(runCmd)
}
