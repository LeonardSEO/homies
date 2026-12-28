package homies

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	vaultService = "homies"
	itemNotFound = 44 // exit code of security
)

// macOS 26 and later refuse the password of a second keychain called login.keychain-db.
func keychainPath(home string) string {
	return filepath.Join(home, "Library", "Keychains", "homies.keychain-db")
}

// security runs Apple's tool with the keychain settings of the given home folder.
func security(home, stdin string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), vaultTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/security", args...)
	cmd.Env = append(os.Environ(), "HOME="+home)
	cmd.Stdin = strings.NewReader(stdin)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("keychain: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(out)), nil
}

// securityWithPassword runs one command through stdin, because other users can see arguments.
func securityWithPassword(home, format string, args ...any) error {
	for i, a := range args {
		args[i] = gitQuote(a.(string))
	}
	_, err := security(home, fmt.Sprintf(format, args...)+"\n", "-i")
	return err
}

func isNotFound(err error) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == itemNotFound
}

// OpenVault unlocks the container's own keychain and makes it the default there.
// Its password is stored in the keychain of the main terminal.
func OpenVault(name, home string) error {
	if err := checkVaultPaths(home); err != nil {
		return err
	}
	realHome, err := RealHome()
	if err != nil {
		return err
	}
	unlock, err := lockVault(home)
	if err != nil {
		return err
	}
	defer unlock()

	keychain := keychainPath(home)
	_, err = os.Stat(keychain)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	isNew := err != nil
	password, err := security(realHome, "", "find-generic-password", "-s", vaultService, "-a", home, "-w")
	switch {
	case err == nil:
	case !isNotFound(err):
		return err
	case !isNew:
		return fmt.Errorf("the password of %s is missing from your main keychain, so its logins cannot be opened", name)
	default:
		password = newPassword()
		if err := securityWithPassword(realHome, "add-generic-password -s "+vaultService+" -a %s -w %s", home, password); err != nil {
			return err
		}
	}
	if isNew {
		for _, dir := range []string{"Keychains", "Preferences"} {
			if err := os.MkdirAll(filepath.Join(home, "Library", dir), 0o700); err != nil {
				return err
			}
		}
		if err := securityWithPassword(home, "create-keychain -p %s %s", password, keychain); err != nil {
			return err
		}
	}
	if !isDefaultKeychain(home, keychain) {
		for _, args := range [][]string{
			{"set-keychain-settings", keychain}, // never lock by itself
			{"list-keychains", "-d", "user", "-s", keychain},
			{"default-keychain", "-d", "user", "-s", keychain},
		} {
			if _, err := security(home, "", args...); err != nil {
				return err
			}
		}
		if !isDefaultKeychain(home, keychain) {
			return errors.New("macOS did not accept the container's keychain")
		}
	}
	return securityWithPassword(home, "unlock-keychain -p %s %s", password, keychain)
}

func isDefaultKeychain(home, keychain string) bool {
	out, err := security(home, "", "default-keychain", "-d", "user")
	if err != nil {
		return false
	}
	have, err1 := os.Stat(strings.Trim(out, `"`))
	want, err2 := os.Stat(keychain)
	return err1 == nil && err2 == nil && os.SameFile(have, want)
}

// StopVault locks the keychain. The next start opens it again.
func StopVault(home string) error {
	if err := checkVaultPaths(home); err != nil {
		return err
	}
	if _, err := os.Stat(keychainPath(home)); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	_, err := security(home, "", "lock-keychain", keychainPath(home))
	return err
}

// DeleteVault removes the keychain and its password.
func DeleteVault(home string) error {
	realHome, err := RealHome()
	if err != nil {
		return err
	}
	if _, err := security(realHome, "", "delete-generic-password", "-s", vaultService, "-a", home); err != nil && !isNotFound(err) {
		return err
	}
	if _, err := os.Stat(keychainPath(home)); err != nil || checkVaultPaths(home) != nil {
		return nil
	}
	_, err = security(home, "", "delete-keychain", keychainPath(home))
	return err
}
