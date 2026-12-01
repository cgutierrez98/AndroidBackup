//go:build windows

package platform

import (
	"os/exec"
	"syscall"
)

// HideWindow configures cmd to run without creating a visible console window on Windows.
func HideWindow(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
