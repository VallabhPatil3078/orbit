package cmd

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/VallabhPatil3078/orbit/pkg/config"
	"github.com/VallabhPatil3078/orbit/pkg/git"
	"github.com/VallabhPatil3078/orbit/pkg/graph"

	"github.com/bmatcuk/doublestar/v4"
)

// pipeline is a checked configuration, ready to run.
type pipeline struct {
	cfg   *config.OrbitConfig
	tiers [][]*graph.Node
}

// locate finds the repository and configuration file for the current
// directory. The repository is nil, with repoErr saying why, outside of one.
func locate() (repo *git.Repo, configPath string, repoErr, err error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, "", nil, err
	}
	// Git prints resolved paths, so start from one as well.
	if resolved, err := filepath.EvalSymlinks(cwd); err == nil {
		cwd = resolved
	}
	root := ""
	if repo, repoErr = git.Open(cwd); repoErr == nil {
		root = repo.Root
	}
	configPath, err = config.Find(cwd, root)
	return repo, configPath, repoErr, err
}

// loadPipeline parses a configuration and checks everything that can be
// checked without running it, so that run and validate always agree.
func loadPipeline(data []byte) (*pipeline, error) {
	cfg, err := config.Parse(data)
	if err != nil {
		return nil, &exitError{exitConfig, fmt.Errorf("invalid %s: %w", config.FileName, err)}
	}

	dag := graph.NewDAG()
	for _, name := range slices.Sorted(maps.Keys(cfg.Tasks)) {
		task := cfg.Tasks[name]
		for _, pattern := range slices.Concat(task.TriggerPaths, task.IgnorePaths) {
			if !doublestar.ValidatePattern(pattern) {
				return nil, &exitError{exitConfig, fmt.Errorf("task %q has invalid path pattern %q", name, pattern)}
			}
		}
		if err := dag.AddNode(name, task.Command, task.WorkingDir, task.DependsOn, task.TriggerPaths, task.IgnorePaths, task.Timeout); err != nil {
			return nil, &exitError{exitConfig, err}
		}
	}
	if err := dag.BuildEdges(); err != nil {
		return nil, &exitError{exitDAG, fmt.Errorf("invalid dependencies: %w", err)}
	}
	tiers, err := dag.TopologicalSort()
	if err != nil {
		return nil, &exitError{exitDAG, err}
	}
	return &pipeline{cfg: cfg, tiers: tiers}, nil
}
