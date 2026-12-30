// Package git asks the git command about the repository Orbit runs in.
package git

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ErrNotRepo means the directory is not inside a git working tree.
var ErrNotRepo = errors.New("not a git repository")

// Repo is a git working tree.
type Repo struct {
	// Root is the absolute path of the top level of the working tree.
	Root string
}

// Open finds the working tree that contains dir.
func Open(dir string) (*Repo, error) {
	env := os.Environ()
	if os.Getenv("GIT_WORK_TREE") == "" {
		// Hooks in linked worktrees receive GIT_DIR, and with only that set
		// git takes the current directory for the top level. Look for the
		// repository on disk first.
		env = without(env, "GIT_DIR")
	}
	out, err := git(dir, env, "rev-parse", "--show-toplevel")
	if err != nil && len(env) != len(os.Environ()) {
		out, err = git(dir, nil, "rev-parse", "--show-toplevel")
	}
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %w", ErrNotRepo, err)
	}
	root := strings.TrimSuffix(strings.TrimSuffix(string(out), "\n"), "\r")
	if root == "" {
		return nil, ErrNotRepo
	}
	return &Repo{Root: filepath.FromSlash(root)}, nil
}

// git runs a command from the top level, which is also what relative paths
// in variables such as GIT_INDEX_FILE are relative to.
func (r *Repo) git(args ...string) ([]byte, error) {
	// Without optional locks, commands such as diff leave the index alone.
	return git(r.Root, append(os.Environ(), "GIT_OPTIONAL_LOCKS=0"), args...)
}

// git runs git in dir. A nil env inherits Orbit's own.
func git(dir string, env []string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		name := args[0]
		for _, arg := range args {
			if !strings.HasPrefix(arg, "-") {
				name = arg
				break
			}
		}
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, fmt.Errorf("git %s: %w: %s", name, err, msg)
		}
		return nil, fmt.Errorf("git %s: %w", name, err)
	}
	return stdout.Bytes(), nil
}

// without returns env with the named variables removed.
func without(env []string, names ...string) []string {
	kept := make([]string, 0, len(env))
next:
	for _, kv := range env {
		for _, name := range names {
			if strings.HasPrefix(kv, name+"=") {
				continue next
			}
		}
		kept = append(kept, kv)
	}
	return kept
}

// splitNUL splits the output of a git command run with -z.
func splitNUL(out []byte) []string {
	s := strings.TrimSuffix(string(out), "\x00")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\x00")
}
