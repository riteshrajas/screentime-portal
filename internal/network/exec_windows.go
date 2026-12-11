//go:build windows

package network

import (
	"os/exec"
	"syscall"
)

// HideWindow configures a child command on Windows to avoid flashing a console window.
func HideWindow(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
