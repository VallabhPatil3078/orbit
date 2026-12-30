// Package runner executes tiers of tasks and supervises their processes.
package runner

import (
	"context"
	"errors"
	"fmt"
	"strings"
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
	Force <-chan struct{}
	// Env replaces the environment of every task; nil inherits Orbit's.
	Env []string
	// TaskEnv adds variables for individual tasks.
	TaskEnv  map[string][]string
	Reporter Reporter
}

// Execute runs each tier's tasks in parallel, one tier after another, and
// stops after the first tier in which a task fails. Cancelling ctx stops
// running tasks and yields ErrInterrupted.
func Execute(ctx context.Context, tiers [][]*graph.Node, opts Options) error {
	rep := &lockedReporter{rep: opts.Reporter}
	for i, tier := range tiers {
		if ctx.Err() != nil {
			reportNotRun(tiers[i:], opts.Skip, rep)
			return ErrInterrupted
		}

		var names []string
		var nodes []*graph.Node
		for _, n := range tier {
			if opts.Skip[n.Name] {
				rep.do(func(r Reporter) {
					r.TaskFinished(TaskResult{Node: n, Status: StatusSkipped, Reason: "no relevant files changed"})
				})
				continue
			}
			names = append(names, n.Name)
			nodes = append(nodes, n)
		}
		if len(nodes) == 0 {
			continue
		}
		rep.do(func(r Reporter) { r.TierStarted(names) })

		results := make([]TaskResult, len(nodes))
		var wg sync.WaitGroup
		for j, n := range nodes {
			wg.Go(func() {
				results[j] = runTask(ctx, n, opts, func(line string) {
					rep.do(func(r Reporter) { r.TaskOutput(n.Name, line) })
				})
				rep.do(func(r Reporter) { r.TaskFinished(results[j]) })
			})
		}
		wg.Wait()

		if err := tierError(results); err != nil {
			reportNotRun(tiers[i+1:], opts.Skip, rep)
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

func tierError(results []TaskResult) error {
	var failed []string
	for _, res := range results {
		if errors.Is(res.Err, ErrTaskTimeout) {
			return ErrTaskTimeout
		}
		if res.Status == StatusFailed {
			failed = append(failed, res.Node.Name)
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("failed: %s", strings.Join(failed, ", "))
	}
	return nil
}

func reportNotRun(tiers [][]*graph.Node, skip map[string]bool, rep *lockedReporter) {
	var names []string
	for _, tier := range tiers {
		for _, n := range tier {
			if !skip[n.Name] {
				names = append(names, n.Name)
			}
		}
	}
	if len(names) > 0 {
		rep.do(func(r Reporter) { r.TasksNotRun(names) })
	}
}
