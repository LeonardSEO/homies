package main

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// lockVault makes other homies processes wait until the returned function runs or this process ends.
func lockVault(home string) (unlock func(), err error) {
	path, err := syscall.UTF16PtrFromString(filepath.Join(filepath.Dir(home), "vault.lock"))
	if err != nil {
		return nil, err
	}
	const sharingViolation = syscall.Errno(32)
	for {
		h, err := syscall.CreateFile(path, syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
		if err == nil {
			return func() { syscall.CloseHandle(h) }, nil
		}
		if err != sharingViolation {
			return nil, err
		}
		time.Sleep(10 * time.Millisecond)
	}
}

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
