//go:build windows

package cmd

import "io/fs"

// executable is always true: Windows files have no such mode.
func executable(fs.FileInfo) bool { return true }
