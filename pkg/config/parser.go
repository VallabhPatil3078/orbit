package config

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

type TaskConfig struct {
	Command      string   `yaml:"command"`
	WorkingDir   string   `yaml:"working_dir"`
	DependsOn    []string `yaml:"depends_on"`
	TriggerPaths []string `yaml:"trigger_paths"`
	IgnorePaths  []string `yaml:"ignore_paths"`
	Timeout      string   `yaml:"timeout"`
}

type OrbitConfig struct {
	Version int                   `yaml:"version"`
	Tasks   map[string]TaskConfig `yaml:"tasks"`

	// Unknown lists unrecognised keys. They are not errors here because a
	// newer Orbit may have added them within the same schema version.
	Unknown []UnknownKey `yaml:"-"`
}

// ParseConfig reads and checks a configuration file.
func ParseConfig(path string) (*OrbitConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

// Parse checks the contents of a configuration file.
func Parse(data []byte) (*OrbitConfig, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	var cfg OrbitConfig
	if err := doc.Decode(&cfg); err != nil {
		return nil, err
	}

	// Checked first: a newer schema may be laid out differently.
	if cfg.Version > 1 {
		return nil, fmt.Errorf("this config requires Orbit schema v2 or later; you're running a v1-compatible build")
	}
	if cfg.Version == 0 {
		cfg.Version = 1
	}

	cfg.Unknown = findUnknownKeys(&doc)
	if len(cfg.Tasks) == 0 {
		return nil, fmt.Errorf("no tasks defined in %s%s", FileName, unknownIn(cfg.Unknown, ""))
	}
	for _, name := range slices.Sorted(maps.Keys(cfg.Tasks)) {
		if strings.TrimSpace(cfg.Tasks[name].Command) == "" {
			return nil, fmt.Errorf("task %q has an empty command%s", name, unknownIn(cfg.Unknown, name))
		}
		if name == "" || strings.ContainsAny(name, " \t\n\r") {
			return nil, fmt.Errorf("task name %q is empty or contains whitespace", name)
		}
	}
	return &cfg, nil
}

// unknownIn describes the unknown keys of one task, or of the top level, since
// a typo is the likeliest reason for a required key to be missing.
func unknownIn(unknown []UnknownKey, task string) string {
	s := ""
	for _, u := range unknown {
		if u.Task == task {
			s += "\n  " + u.String()
		}
	}
	return s
}
