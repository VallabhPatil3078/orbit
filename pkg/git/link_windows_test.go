//go:build windows

package git

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/VallabhPatil3078/orbit/internal/testutil"
)

// CI runs with administrator rights, where symlinks work, so the fallback for
// everyone else is tested directly.
func TestJunction(t *testing.T) {
	t.Parallel()
	dir := testutil.NewRepo(t)
	testutil.Write(t, dir, "staged", "x")
	testutil.Git(t, dir, "add", "staged")
	testutil.Write(t, dir, "with space & more/tool", "x")

	s, err := open(t, dir).Snapshot(filepath.Join(t.TempDir(), "tree"))
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "with space & more")
	link := filepath.Join(s.Dir, "deps (1)")
	if err := createJunction(source, link); err != nil {
		t.Fatal(err)
	}
	s.links = append(s.links, link)
	if _, err := os.Stat(filepath.Join(link, "tool")); err != nil {
		t.Errorf("the junction does not lead anywhere: %v", err)
	}
	if err := s.Remove(); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(s.Dir); err == nil {
		t.Error("the snapshot is still there")
	}
	if _, err := os.Stat(filepath.Join(source, "tool")); err != nil {
		t.Errorf("removing the snapshot reached through the junction: %v", err)
	}
}
