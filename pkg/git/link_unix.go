//go:build !windows

package git

import "os"

func createLink(source, target string) error { return os.Symlink(source, target) }
