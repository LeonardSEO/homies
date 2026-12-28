package main

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
)

func Spawn(path string, argv, env []string) error {
	signal.Notify(make(chan os.Signal, 1), os.Interrupt) // Ctrl-C is for the command, homies waits for it
	cmd := exec.Command(path, argv[1:]...)
	cmd.Env, cmd.Stdin, cmd.Stdout, cmd.Stderr = env, os.Stdin, os.Stdout, os.Stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exitCode(exit.ExitCode())
	}
	return err
}

// OpenVault refuses, because every process of a user shares one Credential Manager.
// shortcut: replace this with a separate logon session, see docs/spike.md.
func OpenVault(name, home string) error {
	if os.Getenv("HOMIES_ALLOW_SHARED_LOGINS") == "1" {
		return nil
	}
	return errors.New("this version cannot separate Windows Credential Manager yet, so nothing was started. Set HOMIES_ALLOW_SHARED_LOGINS=1 to start anyway")
}
