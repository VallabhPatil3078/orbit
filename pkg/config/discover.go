package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// FileName is the name of Orbit's configuration file.
const FileName = "orbit.yaml"

// ErrNotFound means that there is no configuration file to use.
var ErrNotFound = errors.New("no " + FileName + " found")

// Find returns the nearest configuration file, looking in dir and then in its
// parents up to root. With an empty root it looks only in dir.
func Find(dir, root string) (string, error) {
	start := dir
	var rootInfo os.FileInfo
	if root != "" {
		var err error
		if rootInfo, err = os.Stat(root); err != nil {
			return "", err
		}
	}
	for {
		path := filepath.Join(dir, FileName)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path, nil
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		if rootInfo == nil {
			return "", fmt.Errorf("%w in %s", ErrNotFound, start)
		}
		// Compare identity, not text: the paths may differ in case, symlinks
		// or, on Windows, short names.
		info, err := os.Stat(dir)
		if err != nil {
			return "", err
		}
		parent := filepath.Dir(dir)
		if os.SameFile(info, rootInfo) || parent == dir {
			if start == dir {
				return "", fmt.Errorf("%w in %s", ErrNotFound, start)
			}
			return "", fmt.Errorf("%w in %s or its parents up to %s", ErrNotFound, start, dir)
		}
		dir = parent
	}
}
