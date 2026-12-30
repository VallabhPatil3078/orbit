package cmd

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/VallabhPatil3078/orbit/internal/testutil"
)

// fails if src/f, or the file named by the list, does not say good.
const stagedConfig = `run_against: staged
tasks:
  check: {command: tasktool contains good src/f}
`

func stagedRepo(t *testing.T, cfg string) string {
	t.Helper()
	dir := testutil.NewRepo(t)
	testutil.Write(t, dir, "orbit.yaml", cfg)
	testutil.Write(t, dir, "src/f", "base good\n")
	testutil.Git(t, dir, "add", ".")
	testutil.Git(t, dir, "commit", "-qm", "base")
	return dir
}

// stageThenEdit leaves different content in the index and on disk.
func stageThenEdit(t *testing.T, dir, name, staged, disk string) {
	t.Helper()
	testutil.Write(t, dir, name, staged)
	testutil.Git(t, dir, "add", "-f", name)
	testutil.Write(t, dir, name, disk)
}

// fingerprint describes everything a run must leave alone: the files on disk
// with their modes, the index, the configuration and the stash.
func fingerprint(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		if d.IsDir() && d.Name() == ".git" {
			return fs.SkipDir
		}
		info, _ := d.Info()
		content := []byte{}
		if info.Mode().IsRegular() {
			content, _ = os.ReadFile(path)
		}
		fmt.Fprintf(&b, "%s %v %x\n", path, info.Mode(), sha256.Sum256(content))
		return nil
	})
	b.WriteString(testutil.Git(t, dir, "ls-files", "-s"))
	b.WriteString(testutil.Git(t, dir, "status", "--porcelain"))
	b.WriteString(testutil.Git(t, dir, "config", "--local", "--list"))
	b.WriteString(testutil.Git(t, dir, "stash", "list"))
	return b.String()
}

// orbitIn runs orbit with its own temporary directory, and checks that the
// repository is untouched and nothing temporary remains.
func orbitIn(t *testing.T, dir string, args ...string) result {
	t.Helper()
	before := fingerprint(t, dir)
	tmp := t.TempDir()
	c := orbitCommand(t, dir, args...)
	c.Env = append(c.Env, "TMPDIR="+tmp, "TMP="+tmp, "TEMP="+tmp)
	got := runCommand(t, c)
	if after := fingerprint(t, dir); after != before {
		t.Errorf("the run changed the repository:\n--- before\n%s\n--- after\n%s", before, after)
	}
	if left, _ := os.ReadDir(tmp); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
	return got
}

func TestStaged_ChecksStagedContent(t *testing.T) {
	t.Parallel()
	const listed = "tasks: {check: {command: tasktool listed good, trigger_paths: ['src/**']}}\n"
	for _, tc := range []struct {
		name, cfg, staged, disk string
		want                    int
	}{
		{"bad staged, good on disk", stagedConfig, "bad", "good", 3},
		{"good staged, bad on disk", stagedConfig, "good", "bad", 0},
		{"file list, bad staged", "run_against: staged\n" + listed, "bad", "good", 3},
		{"file list, good staged", "run_against: staged\n" + listed, "good", "bad", 0},
		{"default mode checks the disk", listed, "bad", "good", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := stagedRepo(t, tc.cfg)
			stageThenEdit(t, dir, "src/f", tc.staged, tc.disk)
			if got := orbitIn(t, dir, "run"); got.code != tc.want {
				t.Errorf("exit code = %d, want %d\n%s%s", got.code, tc.want, got.stdout, got.stderr)
			}
		})
	}
}

func TestStaged_Flag(t *testing.T) {
	t.Parallel()
	dir := stagedRepo(t, stagedConfig)
	stageThenEdit(t, dir, "src/f", "bad", "good")
	if got := orbitIn(t, dir, "run", "--against", "working_tree"); got.code != 0 {
		t.Errorf("working_tree: %+v", got)
	}
	if got := orbitIn(t, dir, "run", "--base", "HEAD"); got.code != 0 {
		t.Errorf("--base: %+v", got)
	}
	if got := orbitIn(t, dir, "run", "--against", "nonsense"); got.code != 1 {
		t.Errorf("nonsense: %+v", got)
	}
}

// Whatever is on disk, the staged configuration decides how strict to be.
func TestStaged_UnstagedConfigCannotWeakenTheCheck(t *testing.T) {
	t.Parallel()
	for name, disk := range map[string]string{
		"mode removed":  "tasks: {check: {command: exit 0}}",
		"mode changed":  "run_against: working_tree\ntasks: {check: {command: exit 0}}",
		"tasks changed": "run_against: staged\ntasks: {check: {command: exit 0}}",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := stagedRepo(t, stagedConfig)
			stageThenEdit(t, dir, "src/f", "bad", "good")
			testutil.Write(t, dir, "orbit.yaml", disk)
			if got := orbitIn(t, dir, "run"); got.code != 3 {
				t.Errorf("%+v", got)
			}
		})
	}
	for _, cfg := range []string{
		"run_againts: staged\ntasks: {a: {command: exit 0}}",
		"run_against: stagd\ntasks: {a: {command: exit 0}}",
		"run_against: staged\nlink_path: [x]\ntasks: {a: {command: exit 0}}",
		"run_against: staged\nlink_paths: [../x]\ntasks: {a: {command: exit 0}}",
	} {
		if got := orbitIn(t, stagedRepo(t, cfg), "run"); got.code != 1 {
			t.Errorf("%q: %+v", cfg, got)
		}
	}
}

func TestStaged_ThroughGitCommit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name         string
		staged, disk string
		args         []string
		blocked      bool
	}{
		{"commit, bad staged", "bad", "good", nil, true},
		{"commit, good staged", "good", "bad", nil, false},
		{"commit -a takes the disk, good", "bad", "good", []string{"-a"}, false},
		{"commit -a takes the disk, bad", "good", "bad", []string{"-a"}, true},
		{"commit <path> takes the disk, bad", "good", "bad", []string{"src/f"}, true},
	} {
		for _, linked := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, worktree=%v", tc.name, linked), func(t *testing.T) {
				t.Parallel()
				dir := stagedRepo(t, stagedConfig)
				if linked {
					wt := filepath.Join(t.TempDir(), "wt")
					testutil.Git(t, dir, "worktree", "add", "-q", wt)
					dir = wt
				}
				if got := orbit(t, dir, "init"); got.code != 0 {
					t.Fatalf("%+v", got)
				}
				stageThenEdit(t, dir, "src/f", tc.staged, tc.disk)
				c := exec.Command("git", append([]string{"commit", "-qm", "x"}, tc.args...)...)
				c.Dir = dir
				if got := runCommand(t, c); (got.code != 0) != tc.blocked {
					t.Errorf("blocked = %v, want %v\n%s%s", got.code != 0, tc.blocked, got.stdout, got.stderr)
				}
				if got := read(t, dir, "src/f"); got != tc.disk {
					t.Errorf("the file on disk became %q", got)
				}
			})
		}
	}
}

// Git hands hooks variables naming the real repository; a task that runs git
// for its own purposes must not end up changing that repository.
func TestStaged_TasksCannotReachTheRepository(t *testing.T) {
	t.Parallel()
	dir := stagedRepo(t, `run_against: staged
tasks:
  scratch: {command: tasktool scratch-repo}
  outside: {command: tasktool outside-git}
  root: {command: tasktool repo-root}
`)
	wt := filepath.Join(t.TempDir(), "wt")
	testutil.Git(t, dir, "worktree", "add", "-q", wt)
	if got := orbit(t, wt, "init"); got.code != 0 {
		t.Fatalf("%+v", got)
	}
	config := testutil.Git(t, dir, "config", "--local", "--list")
	testutil.Write(t, wt, "new", "x")
	testutil.Git(t, wt, "add", "new")
	c := exec.Command("git", "commit", "-qm", "x")
	c.Dir = wt
	if got := runCommand(t, c); got.code != 0 {
		t.Fatalf("%+v", got)
	}
	if files := testutil.Git(t, wt, "show", "--name-only", "--format=", "HEAD"); files != "new" {
		t.Errorf("committed %q", files)
	}
	if after := testutil.Git(t, dir, "config", "--local", "--list"); after != config {
		t.Errorf("configuration changed:\n%s", after)
	}
}

func TestStaged_SnapshotContents(t *testing.T) {
	t.Parallel()
	cfg := `run_against: staged
tasks:
  absent: {command: tasktool absent announced untracked src/removed}
  attributes: {command: tasktool crlf crlf}
  name: {command: 'tasktool contains staged "odd é name"'}
`
	posix := runtime.GOOS != "windows"
	if posix {
		cfg += `  modes: {command: 'test -L link && test "$(readlink link)" = src/f && test -x script'}
`
	}
	dir := stagedRepo(t, cfg)
	testutil.Write(t, dir, "src/removed", "x")
	testutil.Git(t, dir, "add", ".")
	testutil.Git(t, dir, "commit", "-qm", "x")
	testutil.Git(t, dir, "rm", "-q", "src/removed")
	if posix {
		os.Symlink("src/f", filepath.Join(dir, "link"))
		testutil.Write(t, dir, "script", "#!/bin/sh\n")
		os.Chmod(filepath.Join(dir, "script"), 0o755)
	}
	testutil.Write(t, dir, ".gitattributes", "crlf text eol=crlf\n")
	testutil.Write(t, dir, "crlf", "line\n")
	testutil.Git(t, dir, "add", ".")
	stageThenEdit(t, dir, "odd é name", "staged", "disk")
	testutil.Write(t, dir, ".gitattributes", "crlf -text\n") // not staged
	testutil.Write(t, dir, "untracked", "")
	testutil.Write(t, dir, "announced", "content")
	testutil.Git(t, dir, "add", "-N", "announced")
	if got := orbitIn(t, dir, "run"); got.code != 0 {
		t.Errorf("%s%s", got.stdout, got.stderr)
	}
}

func TestStaged_ConfigInSubdirectory(t *testing.T) {
	t.Parallel()
	dir := stagedRepo(t, "tasks: {top: {command: exit 9}}")
	testutil.Write(t, dir, "app/orbit.yaml", "run_against: staged\ntasks: {a: {command: tasktool contains good g, working_dir: sub}}")
	stageThenEdit(t, dir, "app/sub/g", "good", "bad")
	testutil.Git(t, dir, "add", "app/orbit.yaml")
	if got := orbitIn(t, filepath.Join(dir, "app", "sub"), "run"); got.code != 0 {
		t.Errorf("%+v", got)
	}
}

func TestStaged_NothingStagedYet(t *testing.T) {
	t.Parallel()
	dir := testutil.NewRepo(t)
	if got := orbit(t, dir, "init"); got.code != 0 {
		t.Fatalf("%+v", got)
	}
	if got := orbitIn(t, dir, "run"); got.code != 0 || !strings.Contains(got.stderr, "Nothing has been staged") {
		t.Errorf("%+v", got)
	}
}

func TestStaged_ConflictIsAnError(t *testing.T) {
	t.Parallel()
	dir := stagedRepo(t, stagedConfig)
	testutil.Git(t, dir, "checkout", "-qb", "other")
	testutil.Write(t, dir, "src/f", "other good\n")
	testutil.Git(t, dir, "commit", "-qam", "other")
	testutil.Git(t, dir, "checkout", "-q", "-")
	testutil.Write(t, dir, "src/f", "mine good\n")
	testutil.Git(t, dir, "commit", "-qam", "mine")
	merge := exec.Command("git", "merge", "other")
	merge.Dir = dir
	merge.Run()
	if got := orbitIn(t, dir, "run"); got.code != 1 {
		t.Errorf("%+v", got)
	}
}

func TestStaged_FailingFilterIsAnError(t *testing.T) {
	t.Parallel()
	dir := stagedRepo(t, stagedConfig)
	testutil.Write(t, dir, ".gitattributes", "src/f filter=broken\n")
	testutil.Git(t, dir, "add", ".")
	testutil.Git(t, dir, "config", "filter.broken.smudge", "false")
	testutil.Git(t, dir, "config", "filter.broken.clean", "cat")
	testutil.Git(t, dir, "config", "filter.broken.required", "true")
	if got := orbitIn(t, dir, "run"); got.code != 1 {
		t.Errorf("%+v", got)
	}
}

func TestStaged_LinkPaths(t *testing.T) {
	t.Parallel()
	dir := stagedRepo(t, `run_against: staged
link_paths: [node_modules, web/node_modules, absent]
tasks: {check: {command: tasktool exists node_modules/tool web/node_modules/tool}}
`)
	testutil.Write(t, dir, ".gitignore", "node_modules\n")
	testutil.Write(t, dir, "node_modules/tool", "x")
	testutil.Write(t, dir, "web/node_modules/tool", "x")
	testutil.Git(t, dir, "add", ".gitignore")
	got := orbitIn(t, dir, "run")
	if got.code != 0 || !strings.Contains(got.stderr, "absent does not exist") {
		t.Errorf("%+v", got)
	}
}

func TestStaged_LinkPathsCannotEscapeOrHideFiles(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, link, want string }{
		{"through a tracked symlink", "a/node_modules", "is not a directory"},
		{"over tracked files", "src", "contains tracked files"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if runtime.GOOS == "windows" && tc.link != "src" {
				t.Skip("git does not check out symlinks there by default")
			}
			dir := stagedRepo(t, "run_against: staged\nlink_paths: ["+tc.link+"]\ntasks: {check: {command: exit 0}}\n")
			testutil.Write(t, dir, ".gitignore", "node_modules\n")
			testutil.Write(t, dir, "src/node_modules/tool", "x")
			os.Symlink("src", filepath.Join(dir, "a"))
			testutil.Git(t, dir, "add", ".")
			if got := orbitIn(t, dir, "run"); got.code != 1 || !strings.Contains(got.stderr, tc.want) {
				t.Errorf("%+v", got)
			}
		})
	}
}

// linkWorkspace links a package the way that npm does.
func linkWorkspace(t *testing.T, source, target string) {
	t.Helper()
	if runtime.GOOS != "windows" {
		rel, err := filepath.Rel(filepath.Dir(target), source)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(rel, target); err != nil {
			t.Fatal(err)
		}
		return
	}
	if out, err := exec.Command("cmd", "/C", "mklink", "/J", target, source).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v: %s", err, out)
	}
}

func TestStaged_WarnsWhenDependenciesLeadBack(t *testing.T) {
	t.Parallel()
	dir := stagedRepo(t, `run_against: staged
link_paths: [node_modules, .venv]
tasks: {check: {command: exit 0}}
`)
	testutil.Write(t, dir, ".gitignore", "node_modules\n.venv\n")
	testutil.Write(t, dir, "packages/lib/index", "good")
	testutil.Write(t, dir, ".venv/lib/python3/site-packages/me.pth", filepath.Join(dir, "src")+"\n")
	os.MkdirAll(filepath.Join(dir, "node_modules", "@me"), 0o755)
	linkWorkspace(t, filepath.Join(dir, "packages", "lib"), filepath.Join(dir, "node_modules", "@me", "lib"))
	testutil.Git(t, dir, "add", ".")
	if got := orbitIn(t, dir, "run"); strings.Contains(got.stderr, "refers back") {
		t.Errorf("warned although nothing differs: %s", got.stderr)
	}
	stageThenEdit(t, dir, "packages/lib/index", "bad", "good")
	stageThenEdit(t, dir, "src/f", "bad", "good")
	got := orbitIn(t, dir, "run")
	for _, want := range []string{"packages/lib/index", "src/f"} {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("no warning about %s:\n%s", want, got.stderr)
		}
	}
}

// A read-only directory needs a chmod before it can be deleted. That must not
// follow links to files of the user's.
func TestStaged_CleanupDoesNotFollowLinks(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("needs POSIX modes")
	}
	outside := t.TempDir()
	private := filepath.Join(outside, "private")
	os.WriteFile(private, []byte("x"), 0o600)
	os.Chmod(outside, 0o500)
	t.Cleanup(func() { os.Chmod(outside, 0o700) })

	dir := stagedRepo(t, `run_against: staged
link_paths: [node_modules]
tasks: {check: {command: "mkdir -p ro/x && chmod 500 ro/x ro"}}
`)
	testutil.Write(t, dir, ".gitignore", "node_modules\n")
	testutil.Write(t, dir, "node_modules/tool", "x")
	os.Symlink(outside, filepath.Join(dir, "dirlink"))
	os.Symlink(private, filepath.Join(dir, "filelink"))
	testutil.Git(t, dir, "add", ".")
	if got := orbitIn(t, dir, "run"); got.code != 0 {
		t.Errorf("%+v", got)
	}
	for path, want := range map[string]os.FileMode{outside: 0o500, private: 0o600} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != want {
			t.Errorf("%s: %v, %v", path, info, err)
		}
	}
}

func TestStaged_HintsAtUnlinkedDependencies(t *testing.T) {
	t.Parallel()
	dir := stagedRepo(t, "run_against: staged\ntasks: {check: {command: node_modules/.bin/lint}}")
	testutil.Write(t, dir, ".gitignore", "node_modules\n")
	testutil.Write(t, dir, "node_modules/.bin/lint", "x")
	testutil.Git(t, dir, "add", ".")
	if got := orbitIn(t, dir, "run"); got.code != 3 || !strings.Contains(got.stderr, "link_paths") {
		t.Errorf("%+v", got)
	}
}

func TestInit_LinksInstalledDependencies(t *testing.T) {
	t.Parallel()
	dir := testutil.NewRepo(t)
	testutil.Write(t, dir, "web/package.json", "{}")
	testutil.Git(t, dir, "add", ".")
	testutil.Write(t, dir, "web/node_modules/tool", "x")
	testutil.Write(t, dir, ".venv/bin/python", "x")
	orbit(t, dir, "init")
	if got := read(t, dir, "orbit.yaml"); !strings.Contains(got, `link_paths: [".venv","web/node_modules"]`) {
		t.Error(got)
	}
	if got := orbit(t, dir, "validate"); got.code != 0 {
		t.Errorf("%+v", got)
	}
}

func TestStaged_AbsoluteWorkingDirIsRejected(t *testing.T) {
	t.Parallel()
	dir := stagedRepo(t, stagedConfig)
	testutil.Write(t, dir, "orbit.yaml", "run_against: staged\ntasks: {a: {command: exit 0, working_dir: '"+dir+"/src'}}")
	testutil.Git(t, dir, "add", ".")
	if got := orbitIn(t, dir, "run"); got.code != 1 {
		t.Errorf("%+v", got)
	}
}

func TestWorkingTree_WarnsAboutDifferences(t *testing.T) {
	t.Parallel()
	dir := stagedRepo(t, "tasks: {check: {command: exit 0, trigger_paths: ['src/**']}}")
	stageThenEdit(t, dir, "src/f", "one", "two")
	testutil.Write(t, dir, "src/forgotten", "")
	testutil.Write(t, dir, "elsewhere", "")
	got := orbitIn(t, dir, "run")
	if !strings.Contains(got.stderr, "src/f") || !strings.Contains(got.stderr, "src/forgotten") || strings.Contains(got.stderr, "elsewhere") {
		t.Errorf("%+v", got)
	}
}

func TestStaged_TimeoutCleansUp(t *testing.T) {
	t.Parallel()
	dir := stagedRepo(t, "run_against: staged\ntasks: {a: {command: tasktool sleep, timeout: 1s}}")
	if got := orbitIn(t, dir, "run"); got.code != 4 {
		t.Errorf("%+v", got)
	}
}

func TestStaged_SaysWhatIsNotChecked(t *testing.T) {
	t.Parallel()
	dir := stagedRepo(t, "run_against: staged\ntasks: {check: {command: tasktool contains good src/f, trigger_paths: ['src/**']}}\n")
	if got := orbitIn(t, dir, "run"); strings.Contains(got.stderr, "Not included") {
		t.Errorf("warned although everything is staged: %s", got.stderr)
	}
	testutil.Write(t, dir, "src/f", "broken")
	testutil.Write(t, dir, "src/new", "")
	testutil.Write(t, dir, "elsewhere", "")
	got := orbitIn(t, dir, "run")
	if got.code != 0 || !strings.Contains(got.stderr, "Not included: src/f, src/new\n") {
		t.Errorf("%+v", got)
	}
	if got := orbitIn(t, dir, "run", "--against", "working_tree"); got.code != 3 || strings.Contains(got.stderr, "Not included") {
		t.Errorf("%+v", got)
	}
}

// The README recommends this way to use the list on Windows.
func TestFileListInPowerShell(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "windows" {
		t.Skip("documented for Windows")
	}
	dir := stagedRepo(t, `run_against: staged
tasks:
  check:
    command: 'powershell -NoProfile -Command "$f = Get-Content -Encoding utf8 $env:ORBIT_FILES; if ($f) { tasktool contains good $f; exit $LASTEXITCODE }"'
    trigger_paths: ["src/**"]
`)
	stageThenEdit(t, dir, "src/a é b", "good", "bad")
	stageThenEdit(t, dir, "src/f", "good", "bad")
	if got := orbitIn(t, dir, "run"); got.code != 0 {
		t.Errorf("good: %+v", got)
	}
	stageThenEdit(t, dir, "src/f", "bad", "good")
	if got := orbitIn(t, dir, "run"); got.code != 3 {
		t.Errorf("bad: %+v", got)
	}
}
