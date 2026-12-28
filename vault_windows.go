package main

import (
	"errors"
	"os"
)

// OpenVault refuses, because every process of a user shares one Credential Manager.
// shortcut: replace this with a separate logon session, see docs/spike.md.
func OpenVault(name, home string) error {
	if os.Getenv("HOMIES_ALLOW_SHARED_LOGINS") == "1" {
		return nil
	}
	return errors.New("this version cannot separate Windows Credential Manager yet, so nothing was started. Set HOMIES_ALLOW_SHARED_LOGINS=1 to start anyway")
}

func StopVault(home string) error { return nil }

func DeleteVault(home string) error { return nil }
