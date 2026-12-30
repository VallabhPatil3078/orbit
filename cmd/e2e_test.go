package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/VallabhPatil3078/orbit/internal/testutil"
)

// binDir holds the test binary under other names, and is on PATH. TestMain
// looks at the name it was started with, so that tests and git hooks can
// observe real processes without a separate build step.
var binDir string

func TestMain(m *testing.M) {
	name := filepath.Base(os.Args[0])
	switch strings.TrimSuffix(strings.ToLower(name), ".exe") {
	case "orbit":
		Execute("test")
	case "tasktool":
		if err := taskTool(os.Args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, "tasktool:", err)
			os.Exit(1)
		}
		os.Exit(0)
	}

	testutil.IsolateGit()
	if err := installTools(); err != nil {
		panic(err)
	}
	code := m.Run()
	os.RemoveAll(binDir)
	os.Exit(code)
}

func installTools() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if binDir, err = os.MkdirTemp("", "orbit-test-bin-"); err != nil {
		return err
	}
	for _, name := range []string{"orbit", "tasktool"} {
		path := filepath.Join(binDir, name)
		if runtime.GOOS != "windows" {
			err = os.Symlink(exe, path)
		} else {
			var content []byte
			if content, err = os.ReadFile(exe); err == nil {
				err = os.WriteFile(path+".exe", content, 0o755)
			}
		}
		if err != nil {
			return err
		}
	}
	return os.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

type result struct {
	code           int
	stdout, stderr string
}

// orbitCommand prepares an orbit process that runs in dir.
func orbitCommand(t *testing.T, dir string, args ...string) *exec.Cmd {
	t.Helper()
	c := exec.Command(filepath.Join(binDir, "orbit"), args...)
	c.Dir = dir
	c.Env = os.Environ()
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

func TestExitCodes(t *testing.T) {
	tests := []struct {
		name, config string
		want         int
	}{
		{"success", "tasks: {a: {command: exit 0}}", 0},
		{"malformed yaml", "tasks: [", 1},
		{"invalid pattern", "tasks: {a: {command: exit 0, trigger_paths: ['src/[']}}", 1},
		{"no tasks", "tasks: {}", 1},
		{"unknown dependency", "tasks: {a: {command: exit 0, depends_on: [b]}}", 2},
		{"cycle", "tasks: {a: {command: exit 0, depends_on: [a]}}", 2},
		{"task failure", "tasks: {a: {command: exit 7}}", 3},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := testutil.NewRepo(t)
			testutil.Write(t, dir, "orbit.yaml", tc.config)
			if got := orbit(t, dir, "run"); got.code != tc.want {
				t.Errorf("run: exit code = %d, want %d\n%s%s", got.code, tc.want, got.stdout, got.stderr)
			}
			if tc.want == exitTask {
				return
			}
			if got := orbit(t, dir, "validate"); got.code != tc.want {
				t.Errorf("validate: exit code = %d, want %d\n%s%s", got.code, tc.want, got.stdout, got.stderr)
			}
		})
	}
}

func TestHookBlocksCommit(t *testing.T) {
	t.Parallel()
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

func TestUnknownKeys(t *testing.T) {
	t.Parallel()
	dir := testutil.NewRepo(t)
	testutil.Write(t, dir, "orbit.yaml", "tasks: {a: {command: exit 0, depend_on: [b]}}")
	const hint = `did you mean "depends_on"?`
	if got := orbit(t, dir, "validate"); got.code != 1 || !strings.Contains(got.stderr, hint) {
		t.Errorf("validate: %+v", got)
	}
	if got := orbit(t, dir, "run"); got.code != 0 || !strings.Contains(got.stderr, hint) {
		t.Errorf("run: %+v", got)
	}
}

func TestErrorsArePrintedOnce(t *testing.T) {
	t.Parallel()
	got := orbit(t, testutil.NewRepo(t), "validate", "--nope")
	if got.code != 1 || strings.Count(got.stderr+got.stdout, "unknown flag") != 1 {
		t.Errorf("%+v", got)
	}
}

func TestRunFromSubdirectory(t *testing.T) {
	t.Parallel()
	dir := testutil.NewRepo(t)
	testutil.Write(t, dir, "orbit.yaml", "tasks:\n  a: {command: echo here > at-root}\n  b: {command: echo here > in-lib, working_dir: lib}")
	testutil.Write(t, dir, "lib/deep/x", "")
	if got := orbit(t, filepath.Join(dir, "lib", "deep"), "run"); got.code != 0 {
		t.Fatalf("%+v", got)
	}
	for _, name := range []string{"at-root", "lib/in-lib"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Error(err)
		}
	}
}

func TestPathFilters(t *testing.T) {
	t.Parallel()
	const cfg = "tasks: {a: {command: exit 9, trigger_paths: ['src/**']}}"
	tests := []struct {
		name  string
		setup func(dir string)
		args  []string
		want  int
	}{
		{"irrelevant file", func(dir string) { testutil.Write(t, dir, "docs/a", "x") }, nil, 0},
		{"irrelevant file with --all", func(dir string) { testutil.Write(t, dir, "docs/a", "x") }, []string{"--all"}, 3},
		{"nothing staged", func(string) {}, nil, 3},
		{"non-ASCII name", func(dir string) { testutil.Write(t, dir, "src/é.go", "x") }, nil, 3},
		{"renamed out", func(dir string) { testutil.Git(t, dir, "mv", "src/old", "old") }, nil, 3},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := testutil.NewRepo(t)
			testutil.Write(t, dir, "orbit.yaml", cfg)
			testutil.Write(t, dir, "src/old", "content\n")
			testutil.Git(t, dir, "add", ".")
			testutil.Git(t, dir, "commit", "-qm", "x")
			tc.setup(dir)
			testutil.Git(t, dir, "add", ".")
			if got := orbit(t, dir, append([]string{"run"}, tc.args...)...); got.code != tc.want {
				t.Errorf("exit code = %d, want %d\n%s%s", got.code, tc.want, got.stdout, got.stderr)
			}
		})
	}
}

func TestRunOutsideRepository(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	testutil.Write(t, dir, "orbit.yaml", "tasks: {a: {command: exit 0}}")
	if got := orbit(t, dir, "run"); got.code != 1 || !strings.Contains(got.stderr, "--all") {
		t.Errorf("run: %+v", got)
	}
	if got := orbit(t, dir, "run", "--all"); got.code != 0 {
		t.Errorf("run --all: %+v", got)
	}
}

func TestOutputAppearsOnce(t *testing.T) {
	t.Parallel()
	dir := testutil.NewRepo(t)
	testutil.Write(t, dir, "orbit.yaml", "tasks:\n  good: {command: echo from-good}\n  bad: {command: echo from-bad && exit 1}\n  next: {command: exit 0, depends_on: [bad]}")
	loud := orbit(t, dir, "run").stdout
	quiet := orbit(t, dir, "run", "--quiet").stdout
	for _, c := range []struct {
		mode, out, text string
		want            int
	}{
		{"normal", loud, "from-good", 1}, {"normal", loud, "from-bad", 1},
		{"normal", loud, "exit code 1", 1}, {"normal", loud, "not run: next", 1},
		{"quiet", quiet, "from-good", 0}, {"quiet", quiet, "from-bad", 1},
		{"quiet", quiet, "exit code 1", 1},
	} {
		if got := strings.Count(c.out, c.text); got != c.want {
			t.Errorf("%s mode prints %q %d times, want %d:\n%s", c.mode, c.text, got, c.want, c.out)
		}
	}
}

func TestRunNamedTasks(t *testing.T) {
	t.Parallel()
	dir := testutil.NewRepo(t)
	testutil.Write(t, dir, "orbit.yaml", `tasks:
  generate: {command: echo ran-generate, trigger_paths: [nothing]}
  build: {command: echo ran-build, depends_on: [generate], trigger_paths: [nothing]}
  other: {command: echo ran-other}
`)
	testutil.Git(t, dir, "add", ".")
	got := orbit(t, dir, "run", "build")
	if got.code != 0 || !strings.Contains(got.stdout, "ran-generate") || !strings.Contains(got.stdout, "ran-build") || strings.Contains(got.stdout, "ran-other") {
		t.Errorf("%+v", got)
	}
	if got := orbit(t, dir, "run", "biuld"); got.code != 1 || !strings.Contains(got.stderr, `did you mean "build"?`) {
		t.Errorf("%+v", got)
	}
	if got := orbit(t, dir, "run", "build", "--base", "HEAD"); got.code != 1 {
		t.Errorf("%+v", got)
	}
}

func TestFileLists(t *testing.T) {
	t.Parallel()
	unusual := "src/new\nline"
	if runtime.GOOS == "windows" {
		unusual = "src/new é line" // no line breaks in names there
	}
	dir := testutil.NewRepo(t)
	testutil.Write(t, dir, "orbit.yaml", `tasks:
  show:
    command: tasktool record ..
    working_dir: sub
    trigger_paths: ["src/**"]
    ignore_paths: ["**/*.md"]
`)
	for _, name := range []string{"src/old", "src/gone", "sub/x"} {
		testutil.Write(t, dir, name, "")
	}
	testutil.Git(t, dir, "add", ".")
	testutil.Git(t, dir, "commit", "-qm", "x")

	check := func(names []string, args ...string) {
		t.Helper()
		if got := orbit(t, dir, append([]string{"run"}, args...)...); got.code != 0 {
			t.Fatalf("%+v", got)
		}
		var paths []string
		for _, name := range names {
			paths = append(paths, filepath.Join(dir, name))
		}
		if got, want := read(t, dir, "zero"), strings.Join(paths, "|"); got != want {
			t.Errorf("%q: got %q, want %q", args, got, want)
		}
		if got, want := strings.TrimSuffix(read(t, dir, "lines"), "\n"), strings.Join(paths, "\n"); got != want {
			t.Errorf("%q: lines are %q, want %q", args, got, want)
		}
		if _, err := os.Stat(read(t, dir, "tmpdir")); err == nil {
			t.Error("the lists were not cleaned up")
		}
	}

	testutil.Git(t, dir, "rm", "-q", "src/gone")
	check(nil)
	for _, name := range []string{"src/a b", unusual, "src/notes.md", "docs/x"} {
		testutil.Write(t, dir, name, "")
		testutil.Git(t, dir, "add", name)
	}
	check([]string{"src/a b", unusual})
	check([]string{"src/a b", unusual, "src/old"}, "--all")
	check([]string{"src/a b", unusual, "src/old"}, "show")
}

func TestVersion(t *testing.T) {
	t.Parallel()
	for _, arg := range []string{"version", "--version"} {
		if got := orbit(t, t.TempDir(), arg); got.stdout != "orbit version test\n" {
			t.Errorf("%s: %+v", arg, got)
		}
	}
}

func TestLongLine(t *testing.T) {
	t.Parallel()
	dir := testutil.NewRepo(t)
	testutil.Write(t, dir, "orbit.yaml", "tasks: {a: {command: tasktool long-line, timeout: 1m}}")
	if got := orbit(t, dir, "run"); got.code != 0 || strings.Count(got.stdout, "x") < 200_000 {
		t.Errorf("exit code %d, %d bytes", got.code, len(got.stdout))
	}
}
