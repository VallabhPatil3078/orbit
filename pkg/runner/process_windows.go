//go:build windows

package runner

import (
	"os/exec"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// shellCommand passes the command line verbatim. The default escaping follows
// rules that cmd.exe does not, which mangles quoted arguments. With /S, cmd
// removes exactly the outer pair of quotes.
func shellCommand(command string) *exec.Cmd {
	cmd := exec.Command("cmd")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd /S /C "` + command + `"`}
	return cmd
}

// ProcessTree runs a command in a job object so that the command and its
// descendants can be stopped together. A child created in the instant before
// the command joins the job is not covered.
type ProcessTree struct {
	cmd *exec.Cmd
	mu  sync.Mutex
	job windows.Handle
}

func NewProcessTree(cmd *exec.Cmd) *ProcessTree {
	return &ProcessTree{cmd: cmd}
}

func (pt *ProcessTree) Start() error {
	if err := pt.cmd.Start(); err != nil {
		return err
	}
	// Without a job, Kill falls back to the command's own process.
	if job, err := newJob(uint32(pt.cmd.Process.Pid)); err == nil {
		pt.mu.Lock()
		pt.job = job
		pt.mu.Unlock()
	}
	return nil
}

func newJob(pid uint32) (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{
			LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE,
		},
	}
	_, err = windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	)
	if err == nil {
		var h windows.Handle
		h, err = windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, pid)
		if err == nil {
			err = windows.AssignProcessToJobObject(job, h)
			_ = windows.CloseHandle(h)
		}
	}
	if err != nil {
		_ = windows.CloseHandle(job)
		return 0, err
	}
	return job, nil
}

func (pt *ProcessTree) Wait() error { return pt.cmd.Wait() }

// Close releases the job, which also ends anything still running in it.
func (pt *ProcessTree) Close() {
	pt.mu.Lock()
	defer pt.mu.Unlock()
	if pt.job != 0 {
		_ = windows.CloseHandle(pt.job)
		pt.job = 0
	}
}

// Kill ends the tree at once: Windows has no general equivalent of SIGTERM
// for console programs, so there is no grace period to observe.
func (pt *ProcessTree) Kill(_ time.Duration, _ <-chan struct{}) {
	pt.mu.Lock()
	defer pt.mu.Unlock()
	if pt.job != 0 {
		_ = windows.TerminateJobObject(pt.job, 1)
		return
	}
	_ = pt.cmd.Process.Kill()
}
