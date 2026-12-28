//go:build !windows

package homies

import (
	"os/exec"
	"syscall"
)

// detach keeps a program alive when the terminal closes or gets Ctrl-C.
func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
