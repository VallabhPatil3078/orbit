//go:build windows

package git

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// createLink prefers a symlink. Those need Developer Mode or administrator
// rights, so directories fall back to a junction, which anyone may create.
func createLink(source, target string) error {
	err := os.Symlink(source, target)
	if err == nil {
		return nil
	}
	if info, statErr := os.Stat(source); statErr != nil || !info.IsDir() {
		return fmt.Errorf("%w (linking a file on Windows needs Developer Mode or administrator rights)", err)
	}
	if junctionErr := createJunction(source, target); junctionErr != nil {
		return errors.Join(err, junctionErr)
	}
	return nil
}

func createJunction(source, target string) error {
	cmd := exec.Command("cmd")
	// Verbatim, because cmd does not follow the usual escaping rules. Windows
	// paths cannot contain quotes.
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine: `cmd /D /S /C "mklink /J "` + target + `" "` + source + `""`,
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("mklink: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
