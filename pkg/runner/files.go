package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/VallabhPatil3078/orbit/pkg/graph"
)

// Variables that tell a command where its lists of files are.
const (
	EnvFiles  = "ORBIT_FILES"  // one path per line
	EnvFiles0 = "ORBIT_FILES0" // NUL-terminated paths, safe for any name
)

// WriteFileLists writes, for every task that will run, the files relevant to
// it. It returns the variables to add to each task's environment.
//
// Files are given relative to root, where the tasks will find them, and
// listed as absolute paths. Those that do not exist there, such as deleted
// files, are left out, as are submodules.
func WriteFileLists(dir, root string, tiers [][]*graph.Node, skip map[string]bool, files []string) (map[string][]string, error) {
	type entry struct{ name, path string }
	var present []entry
	for _, name := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if info, err := os.Lstat(path); err == nil && !info.IsDir() {
			present = append(present, entry{name, path})
		}
	}

	env := make(map[string][]string)
	for _, tier := range tiers {
		for _, n := range tier {
			if skip[n.Name] {
				continue
			}
			var lines, nuls strings.Builder
			for _, f := range present {
				ok, err := Matches(n, f.name)
				if err != nil {
					return nil, fmt.Errorf("task %q: %w", n.Name, err)
				}
				if ok {
					lines.WriteString(f.path + "\n")
					nuls.WriteString(f.path + "\x00")
				}
			}
			// Numbered because a task name need not be a valid file name.
			base := filepath.Join(dir, fmt.Sprintf("files-%d", len(env)))
			if err := os.WriteFile(base, []byte(lines.String()), 0o600); err != nil {
				return nil, err
			}
			if err := os.WriteFile(base+".nul", []byte(nuls.String()), 0o600); err != nil {
				return nil, err
			}
			env[n.Name] = []string{EnvFiles + "=" + base, EnvFiles0 + "=" + base + ".nul"}
		}
	}
	return env, nil
}
