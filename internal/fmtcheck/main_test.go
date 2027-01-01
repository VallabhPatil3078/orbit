package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheck(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	good := write("good file.go", "package p\n\nvar x = 1\n")
	bad := write("bad.go", "package p\nvar   x=1\n")
	broken := write("broken.go", "package p\n\nfunc {\n")
	missing := filepath.Join(dir, "missing.go")

	if err := check([]string{good, ""}); err != nil {
		t.Errorf("formatted file: %v", err)
	}
	if err := check(nil); err != nil {
		t.Errorf("no files: %v", err)
	}

	err := check([]string{bad, good, broken, missing})
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, name := range []string{bad, broken, missing} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("%s is not reported in: %v", name, err)
		}
	}
	if strings.Contains(err.Error(), good) {
		t.Errorf("%s is reported in: %v", good, err)
	}
}
