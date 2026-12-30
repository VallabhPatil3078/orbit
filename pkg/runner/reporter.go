package runner

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
)

var (
	iconSuccess       = "✔"
	iconFail          = "✖"
	iconStart         = "🪐"
	iconFinishSuccess = "✨"
	iconFinishFail    = "❌"
)

func init() {
	if runtime.GOOS == "windows" && os.Getenv("WT_SESSION") == "" {
		iconSuccess = "[OK]"
		iconFail = "[FAIL]"
		iconStart = "->"
		iconFinishSuccess = "==="
		iconFinishFail = "[X]"
	}
}

// Reporter handles all CLI output for a run. Implementations do not need to
// be thread-safe: methods are never called concurrently.
type Reporter interface {
	PipelineStarted()
	// TierStarted names the tasks about to run in parallel.
	TierStarted(tasks []string)
	// TaskOutput delivers one line of a running task's output.
	TaskOutput(task, line string)
	// TaskFinished is called for each task that ran or was skipped, as soon
	// as its result is known.
	TaskFinished(res TaskResult)
	// TasksNotRun names tasks that never started because of an earlier
	// failure or interruption.
	TasksNotRun(tasks []string)
	PipelineFinished(success bool, took time.Duration)
}

// TextReporter streams task output as it is produced.
type TextReporter struct{}

func (r *TextReporter) PipelineStarted() {
	fmt.Printf("%s Starting Orbit Pipeline...\n", iconStart)
}

func (r *TextReporter) TierStarted(tasks []string) {
	fmt.Printf("\n[ Orbit ] Running %s...\n", strings.Join(tasks, ", "))
}

func (r *TextReporter) TaskOutput(task, line string) {
	fmt.Printf("[%s] %s\n", task, line)
}

func (r *TextReporter) TaskFinished(res TaskResult) {
	switch res.Status {
	case StatusSkipped:
		fmt.Printf("  - %s (skipped: %s)\n", res.Node.Name, res.Reason)
	case StatusFailed:
		fmt.Println(failureLine(res))
	default:
		fmt.Printf("  %s %s (completed in %s)\n", iconSuccess, res.Node.Name, formatDuration(res.Duration))
	}
}

func (r *TextReporter) TasksNotRun(tasks []string) {
	fmt.Printf("  - not run: %s\n", strings.Join(tasks, ", "))
}

func (r *TextReporter) PipelineFinished(success bool, took time.Duration) {
	if success {
		fmt.Printf("\n%s Orbit pipeline completed successfully in %s!\n", iconFinishSuccess, formatDuration(took))
	} else {
		fmt.Printf("\n%s Orbit pipeline failed after %s!\n", iconFinishFail, formatDuration(took))
	}
}

// QuietReporter prints only failed tasks, with their output, and the final
// status. This is useful for CI/CD environments.
type QuietReporter struct{ text TextReporter }

func (r *QuietReporter) PipelineStarted()          {}
func (r *QuietReporter) TierStarted([]string)      {}
func (r *QuietReporter) TaskOutput(string, string) {}
func (r *QuietReporter) TasksNotRun([]string)      {}

func (r *QuietReporter) TaskFinished(res TaskResult) {
	if res.Status == StatusFailed {
		fmt.Printf("%s\n%s", failureLine(res), res.Output)
	}
}

func (r *QuietReporter) PipelineFinished(success bool, took time.Duration) {
	r.text.PipelineFinished(success, took)
}

func failureLine(res TaskResult) string {
	return fmt.Sprintf("  %s %s (failed after %s: %s)", iconFail, res.Node.Name, formatDuration(res.Duration), res.Reason)
}

func formatDuration(d time.Duration) string {
	switch {
	case d < time.Second:
		return d.Round(time.Millisecond).String()
	case d < time.Minute:
		return d.Round(100 * time.Millisecond).String()
	default:
		return d.Round(time.Second).String()
	}
}

// lockedReporter lets parallel tasks share a Reporter.
type lockedReporter struct {
	mu  sync.Mutex
	rep Reporter
}

func (l *lockedReporter) do(f func(Reporter)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	f(l.rep)
}
