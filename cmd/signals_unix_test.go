//go:build !windows

package cmd

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/VallabhPatil3078/orbit/internal/testutil"
)

// startWithPidfile starts orbit on a task that records its pid, and returns
// once the task is running.
func startWithPidfile(t *testing.T, command string, wrap ...string) (stop func(...syscall.Signal) (int, time.Duration), pid int) {
	t.Helper()
	dir := testutil.NewRepo(t)
	testutil.Write(t, dir, "orbit.yaml", "tasks:\n  a:\n    command: |\n      echo $$ > pid.tmp; mv pid.tmp pid; "+command+"\n")
	c := orbitCommand(t, dir, "run")
	if len(wrap) > 0 {
		sh := append(wrap, c.Path, "run")
		env := c.Env
		c = orbitCommand(t, dir)
		c.Path, c.Args, c.Env = "/bin/sh", sh, env
	}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Process.Kill() })
	deadline := time.Now().Add(10 * time.Second)
	for {
		if b, err := os.ReadFile(filepath.Join(dir, "pid")); err == nil {
			pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("task did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	return func(sigs ...syscall.Signal) (int, time.Duration) {
		start := time.Now()
		for i, s := range sigs {
			if i > 0 {
				time.Sleep(200 * time.Millisecond)
			}
			c.Process.Signal(s)
		}
		c.Wait()
		return c.ProcessState.ExitCode(), time.Since(start)
	}, pid
}

func TestSignals(t *testing.T) {
	tests := []struct {
		name, command string
		sigs          []syscall.Signal
		code          int
		max           time.Duration
	}{
		{"interrupt", "sleep 30", []syscall.Signal{syscall.SIGINT}, 130, 3 * time.Second},
		{"hangup", "sleep 30", []syscall.Signal{syscall.SIGHUP}, 129, 3 * time.Second},
		// Short sleeps, because a shell can lose a signal while starting a long one.
		{"task exits cleanly on TERM", "trap 'exit 0' TERM; while :; do sleep 0.05; done", []syscall.Signal{syscall.SIGTERM}, 143, 3 * time.Second},
		{"second interrupt skips grace", "trap '' TERM; sleep 30", []syscall.Signal{syscall.SIGINT, syscall.SIGINT}, 130, 3 * time.Second},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			stop, pid := startWithPidfile(t, tc.command)
			code, took := stop(tc.sigs...)
			if code != tc.code || took > tc.max {
				t.Errorf("exit %d after %v, want %d within %v", code, took, tc.code, tc.max)
			}
			if err := syscall.Kill(pid, 0); err == nil {
				t.Errorf("task %d is still running", pid)
			}
		})
	}
}

func TestIgnoredHangupStaysIgnored(t *testing.T) {
	t.Parallel()
	stop, _ := startWithPidfile(t, "sleep 1", "sh", "-c", `trap '' HUP; exec "$0" "$@"`)
	if code, _ := stop(syscall.SIGHUP); code != 0 {
		t.Errorf("exit %d: a run under nohup must survive a hangup", code)
	}
}

// Even without a chance to clean up, a run must leave the repository alone.
func TestStaged_StoppedMidTask(t *testing.T) {
	t.Parallel()
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGKILL} {
		t.Run(sig.String(), func(t *testing.T) {
			t.Parallel()
			started := filepath.Join(t.TempDir(), "pid")
			dir := stagedRepo(t, "run_against: staged\ntasks: {a: {command: 'echo $$ > "+started+".tmp; mv "+started+".tmp "+started+"; sleep 30'}}")
			stageThenEdit(t, dir, "src/f", "staged", "disk")
			before := fingerprint(t, dir)
			tmp := t.TempDir()
			c := orbitCommand(t, dir, "run")
			c.Env = append(c.Env, "TMPDIR="+tmp)
			if err := c.Start(); err != nil {
				t.Fatal(err)
			}
			deadline := time.Now().Add(10 * time.Second)
			for {
				if _, err := os.Stat(started); err == nil {
					break
				}
				if time.Now().After(deadline) {
					c.Process.Kill()
					t.Fatal("task did not start")
				}
				time.Sleep(10 * time.Millisecond)
			}
			c.Process.Signal(sig)
			c.Wait()
			b, _ := os.ReadFile(started)
			if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
				defer syscall.Kill(-pid, syscall.SIGKILL) // SIGKILL orphans the task
			}
			if after := fingerprint(t, dir); after != before {
				t.Errorf("the repository changed:\n%s\n---\n%s", before, after)
			}
			if left, _ := os.ReadDir(tmp); sig == syscall.SIGINT && len(left) > 0 {
				t.Errorf("left behind: %v", left)
			}
		})
	}
}
