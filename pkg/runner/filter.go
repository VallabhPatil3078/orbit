package runner

import (
	"fmt"

	"github.com/VallabhPatil3078/orbit/pkg/graph"
	"github.com/bmatcuk/doublestar/v4"
)

// Matches reports whether a changed file is relevant to a task. Ignore
// patterns win over trigger patterns, and a task without trigger patterns is
// interested in every file it does not ignore.
func Matches(n *graph.Node, file string) (bool, error) {
	ignored, err := matchAny(n.IgnorePaths, file)
	if err != nil || ignored {
		return false, err
	}
	if len(n.TriggerPaths) == 0 {
		return true, nil
	}
	return matchAny(n.TriggerPaths, file)
}

func matchAny(patterns []string, file string) (bool, error) {
	for _, pattern := range patterns {
		ok, err := doublestar.Match(pattern, file)
		if err != nil {
			return false, fmt.Errorf("invalid path pattern %q: %w", pattern, err)
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}

// Skips decides which tasks have nothing to do for the changed files. A task
// with its own filters is judged by them alone; a task without filters is
// skipped only when everything it depends on is skipped.
func Skips(tiers [][]*graph.Node, changedFiles []string) (map[string]bool, error) {
	skips := make(map[string]bool)
	for _, tier := range tiers {
		for _, n := range tier {
			skip := false
			switch {
			case len(n.TriggerPaths) > 0 || len(n.IgnorePaths) > 0:
				skip = true
				for _, file := range changedFiles {
					ok, err := Matches(n, file)
					if err != nil {
						return nil, fmt.Errorf("task %q: %w", n.Name, err)
					}
					if ok {
						skip = false
						break
					}
				}
			case len(n.DependsOn) > 0:
				skip = true
				for _, dep := range n.DependsOn {
					if !skips[dep] {
						skip = false
						break
					}
				}
			}
			skips[n.Name] = skip
		}
	}
	return skips, nil
}
