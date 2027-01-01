// Command fmtcheck fails if a changed Go file is not formatted the way gofmt
// would. It reads the list of files from ORBIT_FILES0, so that orbit.yaml can
// run it with the same command on every platform:
//
//	go run ./internal/fmtcheck
package main

import (
	"bytes"
	"errors"
	"fmt"
	"go/format"
	"os"
	"strings"
)

func main() {
	list := os.Getenv("ORBIT_FILES0")
	if list == "" {
		fail(errors.New("ORBIT_FILES0 is not set; run this through orbit"))
	}
	names, err := os.ReadFile(list)
	if err != nil {
		fail(err)
	}
	if err := check(strings.Split(string(names), "\x00")); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "fmtcheck:", err)
	os.Exit(1)
}

// check returns an error that describes every file that is not formatted or
// cannot be parsed. It skips empty names, such as the one after the last NUL.
func check(names []string) error {
	var errs []error
	for _, name := range names {
		if name == "" {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		formatted, err := format.Source(src)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
		} else if !bytes.Equal(src, formatted) {
			errs = append(errs, fmt.Errorf("%s: not formatted, run gofmt -w on it", name))
		}
	}
	return errors.Join(errs...)
}
