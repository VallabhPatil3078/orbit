package cmd

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

// Exit codes, as documented in the README. An interrupted run exits with 128
// plus the signal number instead.
const (
	exitConfig  = 1
	exitDAG     = 2
	exitTask    = 3
	exitTimeout = 4
)

// exitError carries the exit code out of a command. Commands return it rather
// than exiting, so that their deferred cleanup runs.
type exitError struct {
	code int
	err  error // nil if the user has already been told
}

func (e *exitError) Error() string {
	if e.err == nil {
		return fmt.Sprintf("exit status %d", e.code)
	}
	return e.err.Error()
}

func (e *exitError) Unwrap() error { return e.err }

func newRootCmd(version string) *cobra.Command {
	root := &cobra.Command{
		Use:   "orbit",
		Short: "Orbit is a local DAG-based task orchestrator for Git hooks",
		Long: `Orbit intelligently schedules and executes dependent validation tasks 
concurrently to maximize CPU efficiency during your Git pre-commit workflow.`,
		Version:       version,
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	root.AddCommand(newInitCmd(), newRunCmd(), newValidateCmd(), newVersionCmd(version))
	return root
}

// Execute runs the command line and exits.
func Execute(version string) {
	os.Exit(execute(version))
}

func execute(version string) int {
	err := newRootCmd(version).Execute()
	if err == nil {
		return 0
	}
	code := exitConfig
	var exit *exitError
	if errors.As(err, &exit) {
		code = exit.code
		if exit.err == nil {
			return code
		}
	}
	fmt.Fprintf(os.Stderr, "[X] %v\n", err)
	return code
}

// warn tells the user something that does not stop the run.
func warn(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "[!] "+format+"\n", args...)
}
