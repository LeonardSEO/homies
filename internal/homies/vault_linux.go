package homies

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const secretsName = "org.freedesktop.secrets"

func busConfig(home string) string { return filepath.Join(home, ".homies", "bus.conf") }

func vaultPassword(home string) string { return filepath.Join(filepath.Dir(home), "vault-password") }

// vaultCommand prepares a helper that only knows the container, and has no screen to ask questions on.
func vaultCommand(ctx context.Context, home, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = "/"
	cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "LANG=C.UTF-8",
		"XDG_RUNTIME_DIR=" + runtimeDir(home), "DBUS_SESSION_BUS_ADDRESS=" + busAddress(home)}
	return cmd
}

func callBus(home, dest, path, method string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	args = append([]string{"--session", "--print-reply=literal", "--dest=" + dest, path, method}, args...)
	out, err := vaultCommand(ctx, home, "dbus-send", args...).Output()
	if exit := new(exec.ExitError); errors.As(err, &exit) {
		err = fmt.Errorf("%w: %s", err, bytes.TrimSpace(exit.Stderr))
	}
	return strings.TrimSpace(string(out)), err
}

func hasKeyring(home string) bool {
	out, err := callBus(home, "org.freedesktop.DBus", "/", "org.freedesktop.DBus.NameHasOwner", "string:"+secretsName)
	return err == nil && strings.HasSuffix(out, "true")
}

func busAlive(home string) bool {
	c, err := net.Dial("unix", busSocket(home))
	if err == nil {
		c.Close()
	}
	return err == nil
}

// OpenVault starts a private bus and keyring for the container, or reuses the running ones.
// Without gnome-keyring the bus stays empty, and tools keep logins in files in the container.
func OpenVault(name, home string) error {
	if err := checkVaultPaths(home); err != nil {
		return err
	}
	if err := os.MkdirAll(runtimeDir(home), 0o700); err != nil {
		return err
	}
	if _, err := exec.LookPath("gnome-keyring-daemon"); err != nil {
		return nil
	}
	for _, tool := range []string{"dbus-daemon", "dbus-send"} {
		if _, err := exec.LookPath(tool); err != nil {
			return fmt.Errorf("gnome-keyring needs %s: %w", tool, err)
		}
	}
	if longest := filepath.Join(runtimeDir(home), "keyring", "control"); len(longest) > 107 {
		return fmt.Errorf("%s is too long for Linux, use a shorter HOMIES_ROOT", longest)
	}
	unlock, err := lockVault(home)
	if err != nil {
		return err
	}
	defer unlock()

	ctx, cancel := context.WithTimeout(context.Background(), vaultTimeout)
	defer cancel()
	if !busAlive(home) {
		if err := os.Remove(busSocket(home)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		var address strings.Builder
		xml.EscapeText(&address, []byte(busAddress(home)))
		// No service folders: D-Bus must not start a second keyring by itself.
		config := `<busconfig><type>session</type><listen>` + address.String() + `</listen><auth>EXTERNAL</auth>
<policy context="default"><allow send_destination="*" eavesdrop="true"/><allow eavesdrop="true"/><allow own="*"/></policy></busconfig>
`
		if err := replaceIfChanged(busConfig(home), config); err != nil {
			return err
		}
		if err := vaultCommand(ctx, home, "dbus-daemon", "--config-file="+busConfig(home), "--fork", "--nopidfile").Run(); err != nil {
			return fmt.Errorf("dbus-daemon: %w", err)
		}
	}
	if !hasKeyring(home) {
		password, err := os.ReadFile(vaultPassword(home))
		if errors.Is(err, fs.ErrNotExist) {
			if _, err := os.Stat(filepath.Join(home, ".local", "share", "keyrings", "login.keyring")); err == nil {
				return fmt.Errorf("%s is missing, so the logins of %s cannot be opened", vaultPassword(home), name)
			}
			password = []byte(newPassword())
			err = replaceFile(vaultPassword(home), string(password))
		}
		if err != nil {
			return err
		}
		daemon := vaultCommand(ctx, home, "gnome-keyring-daemon", "--unlock", "--daemonize", "--components=secrets")
		daemon.Stdin = strings.NewReader(string(password))
		if err := daemon.Run(); err != nil {
			return fmt.Errorf("gnome-keyring-daemon: %w", err)
		}
		for start := time.Now(); !hasKeyring(home); time.Sleep(20 * time.Millisecond) {
			if time.Since(start) > 10*time.Second {
				return errors.New("gnome-keyring did not start")
			}
		}
	}
	// The daemon also reports success after a wrong password.
	locked, err := callBus(home, secretsName, "/org/freedesktop/secrets/collection/login",
		"org.freedesktop.DBus.Properties.Get", "string:org.freedesktop.Secret.Collection", "string:Locked")
	if err != nil {
		return fmt.Errorf("the keyring of %s does not answer: %w", name, err)
	}
	if !strings.HasSuffix(locked, "false") {
		return fmt.Errorf("the keyring of %s stays locked (%s)", name, locked)
	}
	return nil
}

var busPID = regexp.MustCompile(`uint32 (\d+)$`)

// StopVault ends the private bus. The keyring ends with it, and the next start opens both again.
func StopVault(home string) error {
	if !busAlive(home) {
		return nil
	}
	out, err := callBus(home, "org.freedesktop.DBus", "/", "org.freedesktop.DBus.GetConnectionUnixProcessID", "string:org.freedesktop.DBus")
	m := busPID.FindStringSubmatch(out)
	if err != nil || m == nil {
		return fmt.Errorf("cannot find the bus of this container: %v %s", err, out)
	}
	pid, _ := strconv.Atoi(m[1])
	cmdline, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	if err != nil || !strings.Contains(string(cmdline), "--config-file="+busConfig(home)+"\x00") {
		return fmt.Errorf("process %d is not the bus of this container", pid)
	}
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		return err
	}
	for start := time.Now(); busAlive(home); time.Sleep(20 * time.Millisecond) {
		if time.Since(start) > 5*time.Second {
			return errors.New("the bus of this container does not stop")
		}
	}
	return nil
}

// DeleteVault stops the keyring. Its files go away with the container folder.
func DeleteVault(home string) error { return StopVault(home) }
