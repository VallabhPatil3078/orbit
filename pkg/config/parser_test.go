package config

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestParseConfig_Valid(t *testing.T) {
	tmpFile, _ := os.CreateTemp("", "orbit.yaml")
	defer os.Remove(tmpFile.Name())

	yamlContent := `
tasks:
  build:
    command: "go build"
    depends_on: []
`
	tmpFile.Write([]byte(yamlContent))
	tmpFile.Close()

	cfg, err := ParseConfig(tmpFile.Name())
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(cfg.Tasks) != 1 {
		t.Errorf("expected 1 task, got %d", len(cfg.Tasks))
	}
}

func TestParseConfig_EmptyCommand(t *testing.T) {
	tmpFile, _ := os.CreateTemp("", "orbit.yaml")
	defer os.Remove(tmpFile.Name())

	yamlContent := `
tasks:
  build:
    command: ""
    depends_on: []
`
	tmpFile.Write([]byte(yamlContent))
	tmpFile.Close()

	_, err := ParseConfig(tmpFile.Name())
	if err == nil {
		t.Fatal("expected error for empty command, got nil")
	}
}

func TestParseConfig_InvalidName(t *testing.T) {
	tmpFile, _ := os.CreateTemp("", "orbit.yaml")
	defer os.Remove(tmpFile.Name())

	yamlContent := `
tasks:
  "bad name":
    command: "echo hi"
    depends_on: []
`
	tmpFile.Write([]byte(yamlContent))
	tmpFile.Close()

	_, err := ParseConfig(tmpFile.Name())
	if err == nil {
		t.Fatal("expected error for invalid name, got nil")
	}
}

func TestParseConfig_MalformedYAML(t *testing.T) {
	tmpFile, _ := os.CreateTemp("", "orbit.yaml")
	defer os.Remove(tmpFile.Name())

	yamlContent := `
tasks:
  build:
    command "go build"
`
	tmpFile.Write([]byte(yamlContent))
	tmpFile.Close()

	_, err := ParseConfig(tmpFile.Name())
	if err == nil {
		t.Fatal("expected error for malformed YAML, got nil")
	}
}

func TestParseConfig_ZeroTasks(t *testing.T) {
	tmpFile, _ := os.CreateTemp("", "orbit.yaml")
	defer os.Remove(tmpFile.Name())

	yamlContent := `
tasks: {}
`
	tmpFile.Write([]byte(yamlContent))
	tmpFile.Close()

	_, err := ParseConfig(tmpFile.Name())
	if err == nil {
		t.Fatal("expected error for zero tasks, got nil")
	}
}

func TestParseConfig_VersionDefault(t *testing.T) {
	tmpFile, _ := os.CreateTemp("", "orbit.yaml")
	defer os.Remove(tmpFile.Name())

	// No version specified
	yamlContent := `
tasks:
  build:
    command: "go build"
`
	tmpFile.Write([]byte(yamlContent))
	tmpFile.Close()

	cfg, err := ParseConfig(tmpFile.Name())
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if cfg.Version != 1 {
		t.Errorf("expected version 1, got %d", cfg.Version)
	}
}

func TestParseConfig_VersionUnsupported(t *testing.T) {
	tmpFile, _ := os.CreateTemp("", "orbit.yaml")
	defer os.Remove(tmpFile.Name())

	yamlContent := `
version: 2
tasks:
  build:
    command: "go build"
`
	tmpFile.Write([]byte(yamlContent))
	tmpFile.Close()

	_, err := ParseConfig(tmpFile.Name())
	if err == nil {
		t.Fatal("expected error for version 2, got nil")
	}
	expectedMsg := "this config requires Orbit schema v2 or later"
	if !strings.Contains(err.Error(), expectedMsg) {
		t.Errorf("expected error message to contain %q, got %q", expectedMsg, err.Error())
	}
}

func TestParse_UnknownKeys(t *testing.T) {
	cfg, err := Parse([]byte(`
x-defaults: &d
  timeout: 1m
  ignore_path: ["a"]
task: {}
tasks:
  a:
    <<: *d
    command: "true"
    depend_on: [b]
  b: &b
    command: "true"
    x-note: hi
`))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, u := range cfg.Unknown {
		got = append(got, u.String())
	}
	want := []string{
		`line 5: unknown key "task" (did you mean "tasks"?)`,
		`line 4: task "a": unknown key "ignore_path" (did you mean "ignore_paths"?)`,
		`line 10: task "a": unknown key "depend_on" (did you mean "depends_on"?)`,
		`line 13: task "b": unknown key "x-note"`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if cfg.Tasks["a"].Timeout != "1m" {
		t.Error("merged value was lost")
	}
}

func TestParse_TypoExplainsMissingCommand(t *testing.T) {
	_, err := Parse([]byte("tasks: {a: {comand: x}}"))
	if err == nil || !strings.Contains(err.Error(), `did you mean "command"?`) {
		t.Errorf("err = %v", err)
	}
}

func TestFind(t *testing.T) {
	root := t.TempDir()
	deep := filepath.Join(root, "a", "b")
	os.MkdirAll(deep, 0o755)
	if _, err := Find(deep, root); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
	for _, dir := range []string{root, filepath.Join(root, "a")} { // the nearest wins
		want := filepath.Join(dir, FileName)
		os.WriteFile(want, nil, 0o644)
		if got, err := Find(deep, root); err != nil || got != want {
			t.Errorf("got %q, %v; want %q", got, err, want)
		}
	}
	if _, err := Find(deep, deep); !errors.Is(err, ErrNotFound) {
		t.Error("the search went above the root")
	}
	if _, err := Find(deep, ""); !errors.Is(err, ErrNotFound) {
		t.Error("the search left the directory although there is no root")
	}
}
