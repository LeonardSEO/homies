//go:build !windows

package homies

import "syscall"

// Spawn replaces homies with the command, so signals, the terminal and the exit code need no help.
func Spawn(path string, argv, env []string) error { return syscall.Exec(path, argv, env) }
