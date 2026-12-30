package cmd

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/VallabhPatil3078/orbit/internal/testutil"
)

// TestMain lets the test binary stand in for orbit, so tests can observe real
// exit codes, signals and git hooks without a separate build step.
func TestMain(m *testing.M) {
	if os.Getenv("ORBIT_TEST_MAIN") == "1" {
		Execute()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type result struct {
	code           int
	stdout, stderr string
}

// orbitCommand prepares an orbit process that runs in dir.
func orbitCommand(t *testing.T, dir string, args ...string) *exec.Cmd {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	c := exec.Command(exe, args...)
	c.Dir = dir
	c.Env = append(os.Environ(), "ORBIT_TEST_MAIN=1")
	return c
}

// orbit runs orbit to completion in dir.
func orbit(t *testing.T, dir string, args ...string) result {
	t.Helper()
	return runCommand(t, orbitCommand(t, dir, args...))
}

func runCommand(t *testing.T, c *exec.Cmd) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	c.Stdout, c.Stderr = &stdout, &stderr
	err := c.Run()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatal(err)
	}
	return result{c.ProcessState.ExitCode(), stdout.String(), stderr.String()}
}

// installOnPath puts an executable named orbit on PATH for hooks to find.
func installOnPath(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX wrapper script")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := "#!/bin/sh\nORBIT_TEST_MAIN=1 exec '" + exe + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "orbit"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestExitCodes(t *testing.T) {
	tests := []struct {
		name, config string
		want         int
	}{
		{"success", "tasks: {a: {command: exit 0}}", 0},
		{"no tasks", "tasks: {}", 1},
		{"unknown dependency", "tasks: {a: {command: exit 0, depends_on: [b]}}", 2},
		{"cycle", "tasks: {a: {command: exit 0, depends_on: [a]}}", 2},
		{"task failure", "tasks: {a: {command: exit 7}}", 3},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := testutil.NewRepo(t)
			testutil.Write(t, dir, "orbit.yaml", tc.config)
			if got := orbit(t, dir, "run"); got.code != tc.want {
				t.Errorf("exit code = %d, want %d\n%s%s", got.code, tc.want, got.stdout, got.stderr)
			}
		})
	}
}

func TestHookBlocksCommit(t *testing.T) {
	installOnPath(t)
	dir := testutil.NewRepo(t)
	if got := orbit(t, dir, "init"); got.code != 0 {
		t.Fatalf("init: %+v", got)
	}
	testutil.Write(t, dir, "orbit.yaml", "tasks: {a: {command: exit 1}}")
	testutil.Git(t, dir, "add", ".")

	commit := exec.Command("git", "commit", "-qm", "x")
	commit.Dir = dir
	if got := runCommand(t, commit); got.code == 0 {
		t.Fatalf("commit succeeded despite a failing task: %+v", got)
	}

	testutil.Write(t, dir, "orbit.yaml", "tasks: {a: {command: exit 0}}")
	testutil.Git(t, dir, "add", ".")
	testutil.Git(t, dir, "commit", "-qm", "x")
}
