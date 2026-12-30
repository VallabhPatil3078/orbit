//go:build !windows

package runner

import (
	"errors"
	"os/exec"
	"syscall"
	"time"
)

func shellCommand(command string) *exec.Cmd {
	return exec.Command("sh", "-c", command)
}

// ProcessTree runs a command in its own process group so that the command
// and its descendants can be stopped together.
type ProcessTree struct {
	cmd *exec.Cmd
}

func NewProcessTree(cmd *exec.Cmd) *ProcessTree {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return &ProcessTree{cmd: cmd}
}

func (pt *ProcessTree) Start() error { return pt.cmd.Start() }

func (pt *ProcessTree) Wait() error { return pt.cmd.Wait() }

// Close releases resources held for the tree.
func (pt *ProcessTree) Close() {}

// Kill asks the group to stop, then kills whatever remains once grace has
// passed or force is closed. It returns early if the group is gone.
//
// The group outlives its leader while any member runs. Once it is empty the
// kernel may reuse its number, so each signal is preceded by a check; that
// leaves only a window of microseconds.
func (pt *ProcessTree) Kill(grace time.Duration, force <-chan struct{}) {
	pgid := pt.cmd.Process.Pid
	if groupGone(pgid) {
		return
	}
	_ = syscall.Kill(-pgid, syscall.SIGTERM)

	deadline := time.NewTimer(grace)
	defer deadline.Stop()
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
wait:
	for {
		select {
		case <-poll.C:
			if groupGone(pgid) {
				return
			}
		case <-deadline.C:
			break wait
		case <-force:
			break wait
		}
	}
	if !groupGone(pgid) {
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
	}
}

// groupGone is true only when the kernel says there is no such group. Other
// errors, such as EPERM, mean that something is still there.
func groupGone(pgid int) bool {
	return errors.Is(syscall.Kill(-pgid, 0), syscall.ESRCH)
}
