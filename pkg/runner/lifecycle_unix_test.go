//go:build !windows

package runner

import (
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestRunTask_VeryLongLines(t *testing.T) {
	t.Parallel()
	for _, size := range []string{"200000", "5000000"} {
		res := runOne(t, "head -c "+size+" /dev/zero | tr '\\0' x; echo; echo end", 30*time.Second, 0)
		if res.Status != StatusSuccess || !strings.HasSuffix(res.Output, "\nend\n") {
			t.Errorf("size %s: status %s, reason %q, %d bytes", size, res.Status, res.Reason, len(res.Output))
		}
		if n := strings.Count(res.Output, "x"); strconv.Itoa(n) != size {
			t.Errorf("size %s: only %d bytes captured", size, n)
		}
	}
}

func TestRunTask_CapturesAllOutputOnFailure(t *testing.T) {
	t.Parallel()
	for i := range 100 {
		res := runOne(t, "seq 1 300; printf last; exit 1", 30*time.Second, 0)
		if n := strings.Count(res.Output, "\n"); n != 301 || !strings.HasSuffix(res.Output, "300\nlast\n") {
			t.Fatalf("run %d captured %d lines", i, n)
		}
		if res.Reason != "exit code 1" {
			t.Fatalf("reason = %q", res.Reason)
		}
	}
}

func TestRunTask_TimeoutWithCleanExitIsFailure(t *testing.T) {
	t.Parallel()
	res := runOne(t, "trap 'exit 0' TERM; while :; do sleep 0.05; done", 200*time.Millisecond, 5*time.Second)
	if res.Status != StatusFailed || !errors.Is(res.Err, ErrTaskTimeout) {
		t.Errorf("got %+v", res)
	}
	if res.Duration > 3*time.Second {
		t.Errorf("took %v; the grace period should end as soon as the task does", res.Duration)
	}
}

func TestRunTask_IgnoredTermIsKilled(t *testing.T) {
	t.Parallel()
	res := runOne(t, "trap '' TERM; sleep 20", 200*time.Millisecond, 200*time.Millisecond)
	if !errors.Is(res.Err, ErrTaskTimeout) || res.Duration > 5*time.Second {
		t.Errorf("got %+v", res)
	}
}

func TestRunTask_EscapedDescendantCannotDefeatTimeout(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("setsid"); err != nil {
		t.Skip("setsid not available")
	}
	res := runOne(t, "setsid sleep 8 & exit 0", time.Second, 100*time.Millisecond)
	if !errors.Is(res.Err, ErrTaskTimeout) || res.Duration > 5*time.Second {
		t.Errorf("got %+v", res)
	}
}

func TestRunTask_WaitsForBackgroundOutput(t *testing.T) {
	t.Parallel()
	res := runOne(t, "(sleep 0.5; echo late) & exit 0", 30*time.Second, 0)
	if res.Status != StatusSuccess || res.Output != "late\n" {
		t.Errorf("got %+v", res)
	}
}
