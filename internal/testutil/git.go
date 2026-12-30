// Package testutil holds helpers shared by Orbit's tests.
package testutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// gitLocalEnv mirrors `git rev-parse --local-env-vars`. Git exports some of
// these to hooks, so without clearing them a test run started from a hook
// would operate on the developer's real repository.
var gitLocalEnv = []string{
	"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_CONFIG", "GIT_CONFIG_PARAMETERS",
	"GIT_CONFIG_COUNT", "GIT_OBJECT_DIRECTORY", "GIT_DIR", "GIT_WORK_TREE",
	"GIT_IMPLICIT_WORK_TREE", "GIT_GRAFT_FILE", "GIT_INDEX_FILE",
	"GIT_NO_REPLACE_OBJECTS", "GIT_REPLACE_REF_BASE", "GIT_PREFIX",
	"GIT_SHALLOW_FILE", "GIT_COMMON_DIR", "GIT_INTERNAL_SUPER_PREFIX",
}

// IsolateGit detaches the test process from the user's git configuration and
// from any repository named in the environment. Call it from TestMain; doing
// it once per process leaves tests free to run in parallel.
func IsolateGit() {
	for _, name := range gitLocalEnv {
		_ = os.Unsetenv(name)
	}
	env := map[string]string{
		"GIT_CONFIG_GLOBAL":   os.DevNull,
		"GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME":     "Orbit Test",
		"GIT_AUTHOR_EMAIL":    "test@example.com",
		"GIT_COMMITTER_NAME":  "Orbit Test",
		"GIT_COMMITTER_EMAIL": "test@example.com",
		isolatedMarker:        "1",
	}
	for name, value := range env {
		_ = os.Setenv(name, value)
	}
}

const isolatedMarker = "ORBIT_TEST_GIT_ISOLATED"

// NewRepo creates an empty repository and returns its path with symlinks
// resolved, so that it compares equal to paths printed by git.
func NewRepo(t *testing.T, initArgs ...string) string {
	t.Helper()
	if os.Getenv(isolatedMarker) == "" {
		t.Fatal("call testutil.IsolateGit from TestMain first")
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	Git(t, dir, append([]string{"init", "-q"}, initArgs...)...)
	return dir
}

// Git runs git in dir, failing the test on error, and returns trimmed stdout.
func Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
	}
	return strings.TrimSpace(string(out))
}

// Write creates a file (and its parents) below dir.
func Write(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
