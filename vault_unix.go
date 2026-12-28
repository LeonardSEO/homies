//go:build !windows

package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// Nothing that opens a vault may hang forever, but the user may have to answer a system window first.
const vaultTimeout = time.Minute

// lockVault makes other homies processes wait until the returned function runs or this process ends.
func lockVault(home string) (unlock func(), err error) {
	f, err := os.OpenFile(filepath.Join(filepath.Dir(home), "vault.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, err
	}
	return func() { f.Close() }, nil
}

// checkVaultPaths refuses when a link would make the container change the vault of the main terminal.
func checkVaultPaths(home string) error {
	for _, rel := range vaultPaths() {
		info, err := os.Lstat(filepath.Join(home, filepath.FromSlash(rel)))
		if behindLink(home, rel) || (err == nil && isLink(info)) {
			return fmt.Errorf("%s in this container leads to your main terminal, so nothing was started", rel)
		}
	}
	return nil
}

func newPassword() string {
	b := make([]byte, 32)
	rand.Read(b) // never fails, see crypto/rand
	return hex.EncodeToString(b)
}
