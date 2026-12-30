package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/VallabhPatil3078/orbit/pkg/graph"
)

// drainWait is how long to wait for the end of a killed task's output. A
// descendant that escaped the kill can hold the pipe open indefinitely.
const drainWait = time.Second

// runTask runs one command and returns once it has exited and all of its
// output has been read, or once it has been stopped because ctx ended or its
// time limit passed.
func runTask(ctx context.Context, n *graph.Node, opts Options, onLine func(string)) TaskResult {
	start := time.Now()
	res := TaskResult{Node: n}
	fail := func(err error, reason string) TaskResult {
		res.Status, res.Err, res.Reason = StatusFailed, err, reason
		res.Duration = time.Since(start)
		return res
	}

	dir := opts.Dir
	if n.WorkingDir != "" {
		dir = n.WorkingDir
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(opts.Dir, dir)
		}
		// Checked here because the error from starting a process in a missing
		// directory blames the shell instead.
		if info, err := os.Stat(dir); err != nil {
			return fail(err, fmt.Sprintf("working_dir: %v", err))
		} else if !info.IsDir() {
			err := fmt.Errorf("working_dir: %s is not a directory", dir)
			return fail(err, err.Error())
		}
	}

	timeout := opts.Timeout
	if n.Timeout > 0 {
		timeout = n.Timeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// A real pipe, not an io.Pipe: the child writes to it directly, so
	// waiting for the child and draining its output are separate steps.
	pr, pw, err := os.Pipe()
	if err != nil {
		return fail(err, err.Error())
	}
	defer pr.Close() //nolint:errcheck // read side; nothing to lose

	cmd := shellCommand(n.Command)
	cmd.Dir = dir
	cmd.Env = opts.Env
	cmd.Env = append(cmd.Environ(), opts.TaskEnv[n.Name]...) // Environ adds PWD
	cmd.Stdout, cmd.Stderr = pw, pw

	tree := NewProcessTree(cmd)
	defer tree.Close()
	err = tree.Start()
	_ = pw.Close() // the child has its own copy
	if err != nil {
		return fail(err, err.Error())
	}

	capture := &tailBuffer{max: maxCapture}
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		w := &lineWriter{max: maxLine, emit: func(line string) {
			capture.addLine(line)
			onLine(line)
		}}
		_, _ = io.Copy(w, pr)
		w.Close()
	}()

	exited := make(chan struct{})
	var waitErr error
	go func() {
		defer close(exited)
		waitErr = tree.Wait()
	}()

	// Background children that share the output keep the task alive, so both
	// conditions are needed. Each wait prefers completion over cancellation:
	// a task that really finished at the deadline finished.
	finished := waitFor(ctx, exited)
	leftBehind := finished
	if finished {
		finished = waitFor(ctx, drained)
	}
	if !finished {
		tree.Kill(opts.Grace, opts.Force)
		waitUpTo(drainWait, exited)
		if !waitUpTo(drainWait, drained) {
			_ = pr.Close() // releases the reader
			waitUpTo(drainWait, drained)
		}
	}
	res.Output = capture.String()

	if !finished {
		// Being stopped is a failure whatever the exit code: a task that
		// traps the signal and exits 0 has still not done its work.
		if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fail(ErrInterrupted, "interrupted")
		}
		reason := fmt.Sprintf("timed out after %v", timeout)
		if leftBehind {
			reason += "; the command exited but a background process kept its output open"
		}
		return fail(ErrTaskTimeout, reason)
	}
	if waitErr != nil {
		reason := waitErr.Error()
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) && exitErr.ExitCode() >= 0 {
			reason = fmt.Sprintf("exit code %d", exitErr.ExitCode())
		}
		return fail(waitErr, reason)
	}
	res.Status = StatusSuccess
	res.Duration = time.Since(start)
	return res
}

// waitFor reports whether done closed before ctx ended.
func waitFor(ctx context.Context, done <-chan struct{}) bool {
	select {
	case <-done:
		return true
	case <-ctx.Done():
		select {
		case <-done:
			return true
		default:
			return false
		}
	}
}

func waitUpTo(d time.Duration, done <-chan struct{}) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-done:
		return true
	case <-timer.C:
		return false
	}
}
