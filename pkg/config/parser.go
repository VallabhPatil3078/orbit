package config

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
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

// Values of OrbitConfig.RunAgainst.
const (
	WorkingTree = "working_tree" // files as they are on disk; the default
	Staged      = "staged"       // a separate copy of what is being committed
)

type OrbitConfig struct {
	Version int `yaml:"version"`
	// RunAgainst selects the files that tasks see.
	RunAgainst string `yaml:"run_against"`
	// LinkPaths are untracked paths, relative to the top of the repository,
	// to make available when running against staged files.
	LinkPaths []string `yaml:"link_paths"`

	Tasks map[string]TaskConfig `yaml:"tasks"`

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
	if cfg.RunAgainst == "" {
		cfg.RunAgainst = WorkingTree
	}
	if err := CheckRunAgainst(cfg.RunAgainst); err != nil {
		return nil, fmt.Errorf("run_against: %w", err)
	}
	for _, path := range cfg.LinkPaths {
		clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(path)))
		if !filepath.IsLocal(filepath.FromSlash(path)) || clean == "." || clean == ".git" || strings.HasPrefix(clean, ".git/") {
			return nil, fmt.Errorf("link_paths: %q must be a relative path inside the repository", path)
		}
	}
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

// CheckRunAgainst rejects values that RunAgainst cannot have.
func CheckRunAgainst(value string) error {
	if value != WorkingTree && value != Staged {
		return fmt.Errorf("%q is not one of %s, %s", value, Staged, WorkingTree)
	}
	return nil
}

// MisspelledMode returns an unknown key that was probably meant to control
// what tasks run against. Ignoring one would silently weaken the check, so
// unlike other unknown keys it must not be passed over.
func (c *OrbitConfig) MisspelledMode() (UnknownKey, bool) {
	for _, u := range c.Unknown {
		if u.Task == "" && (u.Suggestion == "run_against" || u.Suggestion == "link_paths") {
			return u, true
		}
	}
	return UnknownKey{}, false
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
