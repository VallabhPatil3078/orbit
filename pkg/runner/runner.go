// Package runner executes tiers of tasks and supervises their processes.
package runner

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/VallabhPatil3078/orbit/pkg/graph"
)

type TaskStatus string

const (
	StatusSuccess TaskStatus = "Success"
	StatusFailed  TaskStatus = "Failed"
	StatusSkipped TaskStatus = "Skipped"
)

var (
	// ErrTaskTimeout means at least one task exceeded its time limit.
	ErrTaskTimeout = errors.New("one or more tasks timed out")
	// ErrInterrupted means the run was cancelled before it completed.
	ErrInterrupted = errors.New("interrupted")
)

// TaskResult describes how one task ended.
type TaskResult struct {
	Node     *graph.Node
	Status   TaskStatus
	Output   string
	Reason   string // why the task failed, for people
	Err      error  // ErrTaskTimeout, ErrInterrupted or the process error
	Duration time.Duration
}

// Options configures Execute.
type Options struct {
	// Dir is where commands run and what a relative working_dir is relative
	// to. Empty means the current directory.
	Dir string
	// Skip names the tasks that must not run; see Skips.
	Skip map[string]bool
	// Timeout applies to tasks that set none of their own.
	Timeout time.Duration
	// Grace is how long a task may take to stop before it is killed.
	Grace time.Duration
	// Force, once closed, cuts short any remaining grace period.
	Force    <-chan struct{}
	Reporter Reporter
}

// Execute runs each tier's tasks in parallel, one tier after another, and
// stops after the first tier in which a task fails. Cancelling ctx stops
// running tasks and yields ErrInterrupted.
func Execute(ctx context.Context, tiers [][]*graph.Node, opts Options) error {
	for i, tier := range tiers {
		if ctx.Err() != nil {
			return ErrInterrupted
		}

		names := make([]string, len(tier))
		for j, n := range tier {
			names[j] = n.Name
		}
		opts.Reporter.TierStarted(i, names)

		results := make([]TaskResult, len(tier))
		var wg sync.WaitGroup
		for j, n := range tier {
			opts.Reporter.TaskStarted(n.Name)
			if opts.Skip[n.Name] {
				results[j] = TaskResult{Node: n, Status: StatusSkipped}
				continue
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				results[j] = runTask(ctx, n, opts)
			}()
		}
		wg.Wait()

		if err := reportTier(i, results, opts.Reporter); err != nil {
			if ctx.Err() != nil {
				return ErrInterrupted
			}
			return err
		}
	}
	// A signal that lands while the last tasks finish still counts: whoever
	// sent it does not expect the commit to go ahead.
	if ctx.Err() != nil {
		return ErrInterrupted
	}
	return nil
}

func reportTier(tier int, results []TaskResult, rep Reporter) error {
	var failed []string
	timedOut := false
	for _, res := range results {
		name := res.Node.Name
		switch res.Status {
		case StatusSkipped:
			rep.TaskSkipped(name, "no relevant files changed")
		case StatusFailed:
			rep.TaskFailed(name, res.Reason, res.Output)
			failed = append(failed, name)
			timedOut = timedOut || errors.Is(res.Err, ErrTaskTimeout)
		default:
			rep.TaskSucceeded(name)
		}
	}
	switch {
	case timedOut:
		return ErrTaskTimeout
	case len(failed) == 1:
		return fmt.Errorf("task %s failed", failed[0])
	case len(failed) > 1:
		return fmt.Errorf("%d tasks failed in tier %d", len(failed), tier)
	}
	return nil
}
