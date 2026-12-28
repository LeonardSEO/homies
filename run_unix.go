//go:build !windows

package main

import "syscall"

// Spawn replaces homies with the command, so signals, the terminal and the exit code need no help.
func Spawn(path string, argv, env []string) error { return syscall.Exec(path, argv, env) }

// OpenVault has nothing to open yet. On macOS a container has no keychain, on Linux ContainerEnv points to an empty bus.
func OpenVault(name, home string) error { return nil }
