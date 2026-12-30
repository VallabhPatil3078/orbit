package cmd

import (
	"context"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
)

// signals tracks requests to stop. The first cancels the run and lets tasks
// shut down; the second closes force, which ends their grace period.
type signals struct {
	first atomic.Int32
	force chan struct{}
}

// watchSignals listens for signals that would otherwise end Orbit while its
// tasks kept running. Ones already ignored stay ignored, as nohup relies on.
func watchSignals() (context.Context, *signals) {
	s := &signals{force: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan os.Signal, 2)
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGPIPE} {
		if !signal.Ignored(sig) {
			signal.Notify(ch, sig)
		}
	}
	go func() {
		for sig := range ch {
			n, _ := sig.(syscall.Signal)
			if s.first.CompareAndSwap(0, int32(n)) {
				cancel()
				continue
			}
			// Repeated broken pipes come from our own output, not from
			// someone asking us to hurry.
			if n != syscall.SIGPIPE {
				close(s.force)
				return
			}
		}
	}()
	return ctx, s
}

// exitCode follows the shell convention of 128 plus the signal number.
func (s *signals) exitCode() int { return 128 + int(s.first.Load()) }
