package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/VallabhPatil3078/orbit/pkg/graph"
)

func TestExecute_Success(t *testing.T) {
	t.Parallel()
	node1 := &graph.Node{Name: "echo1", Command: "echo 1"}
	node2 := &graph.Node{Name: "echo2", Command: "echo 2"}

	tiers := [][]*graph.Node{
		{node1, node2},
	}

	rep := NewMockReporter()
	err := Execute(context.Background(), tiers, Options{Reporter: rep, Timeout: 10 * time.Minute, Grace: 5 * time.Second})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

func TestExecute_Failure(t *testing.T) {
	t.Parallel()
	nodeFail := &graph.Node{Name: "fail_task", Command: "exit 1"}
	tiers := [][]*graph.Node{
		{nodeFail},
	}
	rep := NewMockReporter()
	err := Execute(context.Background(), tiers, Options{Reporter: rep, Timeout: 10 * time.Minute, Grace: 5 * time.Second})
	if err == nil {
		t.Fatal("expected an error because the task fails, got nil")
	}
}

func TestExecute_RunsConcurrently(t *testing.T) {
	t.Parallel()
	var sleepCmd string
	if runtime.GOOS == "windows" {
		// Use ping instead of powershell to avoid slow startup times in CI causing false positive test failures
		sleepCmd = "ping 127.0.0.1 -n 2 > nul"
	} else {
		sleepCmd = "sleep 1"
	}

	node1 := &graph.Node{Name: "sleep1", Command: sleepCmd}
	node2 := &graph.Node{Name: "sleep2", Command: sleepCmd}

	tiers := [][]*graph.Node{
		{node1, node2},
	}

	start := time.Now()
	rep := NewMockReporter()
	err := Execute(context.Background(), tiers, Options{Reporter: rep, Timeout: 10 * time.Minute, Grace: 5 * time.Second})
	duration := time.Since(start)

	if err != nil {
		t.Fatalf("unexpected error executing tiers: %v", err)
	}

	if duration >= 3000*time.Millisecond {
		t.Errorf("expected execution time < 3.0s, got %v (implies tasks ran sequentially)", duration)
	}
}

func TestExecute_Timeout(t *testing.T) {
	t.Parallel()
	var sleepCmd string
	if runtime.GOOS == "windows" {
		// Ping for ~6 seconds
		sleepCmd = "ping 127.0.0.1 -n 6 > nul"
	} else {
		sleepCmd = "sleep 5"
	}

	nodeSlow := &graph.Node{Name: "slow_task", Command: sleepCmd}
	tiers := [][]*graph.Node{{nodeSlow}}

	rep := NewMockReporter()

	// Inject a very short timeout (50ms)
	err := Execute(context.Background(), tiers, Options{Reporter: rep, Timeout: 50 * time.Millisecond, Grace: 50 * time.Millisecond})

	if !errors.Is(err, ErrTaskTimeout) {
		t.Fatalf("expected ErrTaskTimeout, got %v", err)
	}
}

func TestExecute_ProcessTreeCleanup(t *testing.T) {
	t.Parallel()
	// This tests that when Orbit kills a task, it kills the entire process tree, not just the parent.
	var shellCmd string
	var pidFile string
	if runtime.GOOS == "windows" {
		shellCmd = "ping 127.0.0.1 -n 6 > nul"
	} else {
		// Write the background process PID to a file so we can check it later
		pidFile = "test_grandchild.pid"
		shellCmd = fmt.Sprintf("sleep 5 & echo $! > %s; wait", pidFile)
		defer os.Remove(pidFile)
	}

	nodeTree := &graph.Node{Name: "tree_task", Command: shellCmd}
	tiers := [][]*graph.Node{{nodeTree}}

	rep := NewMockReporter()

	err := Execute(context.Background(), tiers, Options{Reporter: rep, Timeout: 50 * time.Millisecond, Grace: 50 * time.Millisecond})

	if !errors.Is(err, ErrTaskTimeout) {
		t.Fatalf("expected ErrTaskTimeout, got %v", err)
	}

	if runtime.GOOS != "windows" {
		// Read the PID from the file
		pidBytes, err := os.ReadFile(pidFile)
		if err == nil && len(pidBytes) > 0 {
			pidStr := strings.TrimSpace(string(pidBytes))
			// Check if process is still alive using kill -0
			checkCmd := exec.Command("sh", "-c", fmt.Sprintf("kill -0 %s", pidStr))
			if checkCmd.Run() == nil {
				t.Fatalf("Grandchild process %s is still alive! Process tree was not cleaned up.", pidStr)
			}
		} else {
			t.Logf("Warning: Could not read pidfile, skipping assertion. Err: %v", err)
		}
	}
}

func runOne(t *testing.T, command string, timeout, grace time.Duration) TaskResult {
	t.Helper()
	n := &graph.Node{Name: "task", Command: command}
	return runTask(context.Background(), n, Options{Timeout: timeout, Grace: grace}, func(string) {})
}

func TestLineWriter(t *testing.T) {
	t.Parallel()
	var got []string
	w := &lineWriter{max: 4, emit: func(s string) { got = append(got, s) }}
	for _, chunk := range []string{"a", "b\r\n\n", "abcd\n", "abcdef\nta", "il"} {
		io.WriteString(w, chunk)
	}
	w.Close()
	want := []string{"ab", "", "abcd", "abcd", "ef", "tail"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestTailBuffer(t *testing.T) {
	t.Parallel()
	b := &tailBuffer{max: 10}
	for i := range 100 {
		b.addLine(fmt.Sprintf("%03d", i))
	}
	if got, want := b.String(), "[orbit: 392 bytes omitted]\n098\n099\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRunTask_MissingWorkingDir(t *testing.T) {
	t.Parallel()
	n := &graph.Node{Name: "task", Command: "echo hi", WorkingDir: "no-such-dir"}
	res := runTask(context.Background(), n, Options{Timeout: time.Minute}, func(string) {})
	if res.Status != StatusFailed || !strings.Contains(res.Reason, "no-such-dir") {
		t.Errorf("got %+v", res)
	}
}

func TestRunTask_Quoting(t *testing.T) {
	t.Parallel()
	want := "a b\n"
	if runtime.GOOS == "windows" {
		want = "\"a b\"\n" // cmd's echo prints its quotes
	}
	if res := runOne(t, `echo "a b"`, time.Minute, 0); res.Output != want {
		t.Errorf("output = %q, want %q", res.Output, want)
	}
}

func TestExecute_CancelledBeforeStart(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	n := &graph.Node{Name: "task", Command: "exit 0"}
	rep := NewMockReporter()
	err := Execute(ctx, [][]*graph.Node{{n}}, Options{Reporter: rep, Timeout: time.Minute})
	if !errors.Is(err, ErrInterrupted) || rep.SucceededTasks["task"] {
		t.Errorf("err = %v, succeeded = %v", err, rep.SucceededTasks)
	}
}

func TestExecute_ReportsUnstartedTasks(t *testing.T) {
	t.Parallel()
	tiers := [][]*graph.Node{
		{{Name: "ok", Command: "echo one"}, {Name: "bad", Command: "exit 1"}},
		{{Name: "later", Command: "exit 0"}, {Name: "skipped", Command: "exit 0"}},
	}
	rep := NewMockReporter()
	err := Execute(context.Background(), tiers, Options{
		Reporter: rep, Timeout: time.Minute, Skip: map[string]bool{"skipped": true},
	})
	if err == nil || !rep.SucceededTasks["ok"] || !rep.FailedTasks["bad"] || !slices.Equal(rep.NotRun, []string{"later"}) {
		t.Errorf("err = %v, reporter = %+v", err, rep)
	}
	if !slices.Equal(rep.Lines["ok"], []string{"one"}) {
		t.Errorf("lines = %q", rep.Lines)
	}
}
