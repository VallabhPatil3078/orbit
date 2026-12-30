package cmd

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/VallabhPatil3078/orbit/internal/suggest"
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

// only narrows the pipeline to the named tasks and everything they depend on.
func (p *pipeline) only(names []string) error {
	keep := make(map[string]bool)
	var add func(name string)
	add = func(name string) {
		if !keep[name] {
			keep[name] = true
			for _, dep := range p.cfg.Tasks[name].DependsOn {
				add(dep)
			}
		}
	}
	for _, name := range names {
		if _, ok := p.cfg.Tasks[name]; !ok {
			known := slices.Sorted(maps.Keys(p.cfg.Tasks))
			if s := suggest.Closest(name, known); s != "" {
				return fmt.Errorf("unknown task %q (did you mean %q?)", name, s)
			}
			return fmt.Errorf("unknown task %q; the tasks are: %s", name, strings.Join(known, ", "))
		}
		add(name)
	}

	var tiers [][]*graph.Node
	for _, tier := range p.tiers {
		tier = slices.DeleteFunc(tier, func(n *graph.Node) bool { return !keep[n.Name] })
		if len(tier) > 0 {
			tiers = append(tiers, tier)
		}
	}
	p.tiers = tiers
	return nil
}
