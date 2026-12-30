package git

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/VallabhPatil3078/orbit/internal/testutil"
)

func TestMain(m *testing.M) {
	testutil.IsolateGit()
	os.Exit(m.Run())
}

func open(t *testing.T, dir string) *Repo {
	t.Helper()
	r, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func commitAll(t *testing.T, dir, msg string) {
	t.Helper()
	testutil.Git(t, dir, "add", "-A")
	testutil.Git(t, dir, "commit", "-qm", msg)
}

func TestOpen(t *testing.T) {
	t.Parallel()
	dir := testutil.NewRepo(t)
	testutil.Write(t, dir, "a/b/f", "")
	if got := open(t, filepath.Join(dir, "a", "b")).Root; got != dir {
		t.Errorf("Root = %q, want %q", got, dir)
	}
	if _, err := Open(t.TempDir()); !errors.Is(err, ErrNotRepo) {
		t.Errorf("err = %v, want ErrNotRepo", err)
	}
}

func TestStagedFiles(t *testing.T) {
	t.Parallel()
	for _, format := range []string{"sha1", "sha256"} {
		t.Run(format, func(t *testing.T) {
			t.Parallel()
			names := []string{"src/plain.go", "src/é.go", "src/a b.go"}
			if runtime.GOOS != "windows" {
				names = append(names, " edge ", "q\"uote", "new\nline")
			}
			dir := testutil.NewRepo(t, "--object-format="+format)
			for _, n := range names {
				testutil.Write(t, dir, n, "x")
			}
			testutil.Git(t, dir, "add", ".")
			got, err := open(t, dir).StagedFiles()
			slices.Sort(got)
			slices.Sort(names)
			if err != nil || !slices.Equal(got, names) {
				t.Errorf("got %q, %v; want %q", got, err, names)
			}
		})
	}
}

func TestStagedFiles_RenameAndDelete(t *testing.T) {
	t.Parallel()
	dir := testutil.NewRepo(t)
	testutil.Write(t, dir, "src/a", "some content\n")
	testutil.Write(t, dir, "src/gone", "other content\n")
	commitAll(t, dir, "one")
	testutil.Write(t, dir, "docs/x", "")
	testutil.Git(t, dir, "mv", "src/a", "docs/a")
	testutil.Git(t, dir, "rm", "-q", "src/gone")
	got, err := open(t, dir).StagedFiles()
	if want := []string{"docs/a", "src/a", "src/gone"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("got %q, %v; want %q", got, err, want)
	}
}

func TestFilesSince(t *testing.T) {
	t.Parallel()
	dir := testutil.NewRepo(t, "-b", "main")
	testutil.Write(t, dir, "shared", "1")
	commitAll(t, dir, "one")
	testutil.Git(t, dir, "checkout", "-qb", "feature")
	testutil.Write(t, dir, "mine", "1")
	commitAll(t, dir, "two")
	testutil.Git(t, dir, "checkout", "-q", "main")
	testutil.Write(t, dir, "theirs", "1")
	commitAll(t, dir, "three")
	testutil.Git(t, dir, "checkout", "-q", "feature")
	testutil.Write(t, dir, "shared", "2") // not committed

	r := open(t, dir)
	got, notice, err := r.FilesSince("main")
	if want := []string{"mine", "shared"}; err != nil || notice != "" || !slices.Equal(got, want) {
		t.Errorf("got %q, %q, %v; want %q", got, notice, err, want)
	}

	testutil.Git(t, dir, "checkout", "-q", "--orphan", "island")
	testutil.Git(t, dir, "commit", "-qm", "unrelated")
	if got, notice, err := r.FilesSince("main"); err != nil || notice == "" || !slices.Contains(got, "theirs") {
		t.Errorf("unrelated history: got %q, %q, %v", got, notice, err)
	}

	for _, ref := range []string{"nope", "--output=pwn", "-h"} {
		if _, _, err := r.FilesSince(ref); err == nil {
			t.Errorf("ref %q: expected an error", ref)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "pwn")); err == nil {
		t.Error("a ref was interpreted as an option")
	}
}
