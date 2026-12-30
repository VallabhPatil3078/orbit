package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// taskTool is what test configurations use as their commands. Unlike shell
// utilities, it behaves the same on every platform.
func taskTool(args []string) error {
	verb, args := args[0], args[1:]
	switch verb {
	case "contains": // text, file...
		for _, name := range args[1:] {
			if err := contains(args[0], name); err != nil {
				return err
			}
		}
	case "listed": // text; checks every file that Orbit lists
		names, err := listedFiles()
		if err != nil {
			return err
		}
		if len(names) == 0 {
			return errors.New("the list is empty")
		}
		for _, name := range names {
			if err := contains(args[0], name); err != nil {
				return err
			}
		}
	case "record": // directory; saves what Orbit passed to the task
		names, err := listedFiles()
		if err != nil {
			return err
		}
		lines, err := os.ReadFile(os.Getenv("ORBIT_FILES"))
		if err != nil {
			return err
		}
		return errors.Join(
			os.WriteFile(filepath.Join(args[0], "zero"), []byte(strings.Join(names, "|")), 0o644),
			os.WriteFile(filepath.Join(args[0], "lines"), lines, 0o644),
			os.WriteFile(filepath.Join(args[0], "tmpdir"), []byte(filepath.Dir(os.Getenv("ORBIT_FILES"))), 0o644),
		)
	case "exists":
		for _, name := range args {
			if _, err := os.Stat(name); err != nil {
				return err
			}
		}
	case "absent":
		for _, name := range args {
			if _, err := os.Lstat(name); err == nil {
				return fmt.Errorf("%s exists", name)
			}
		}
	case "crlf":
		b, err := os.ReadFile(args[0])
		if err != nil {
			return err
		}
		if !bytes.HasSuffix(b, []byte("\r\n")) {
			return fmt.Errorf("%s does not end in CRLF: %q", args[0], b)
		}
	case "scratch-repo": // uses git for something unrelated to the commit
		dir, err := os.MkdirTemp("", "scratch")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		if err := os.WriteFile(filepath.Join(dir, "leaked"), nil, 0o644); err != nil {
			return err
		}
		for _, args := range [][]string{{"init", "-q"}, {"add", "leaked"}} {
			c := exec.Command("git", args...)
			c.Dir = dir
			if out, err := c.CombinedOutput(); err != nil {
				return fmt.Errorf("git %s: %w: %s", args[0], err, out)
			}
		}
	case "outside-git":
		if out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output(); err == nil {
			return fmt.Errorf("inside repository %s", out)
		}
	case "repo-root":
		_, err := os.Stat(filepath.Join(os.Getenv("ORBIT_REPO_ROOT"), ".git"))
		return err
	case "long-line":
		fmt.Println(strings.Repeat("x", 200_000))
	case "sleep":
		time.Sleep(time.Minute)
	default:
		return fmt.Errorf("unknown verb %q", verb)
	}
	return nil
}

func contains(text, name string) error {
	b, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	if !bytes.Contains(b, []byte(text)) {
		return fmt.Errorf("%s does not contain %q", name, text)
	}
	return nil
}

func listedFiles() ([]string, error) {
	b, err := os.ReadFile(os.Getenv("ORBIT_FILES0"))
	if err != nil || len(b) == 0 {
		return nil, err
	}
	return strings.Split(strings.TrimSuffix(string(b), "\x00"), "\x00"), nil
}
