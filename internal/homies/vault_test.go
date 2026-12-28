//go:build !windows

package homies

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func vaultContainers(t *testing.T, names ...string) string {
	t.Helper()
	if runtime.GOOS == "linux" {
		if _, err := exec.LookPath("secret-tool"); err != nil {
			t.Skip("no gnome-keyring")
		}
	}
	real := containers(t, names...)
	t.Cleanup(func() {
		for _, n := range names {
			StopVault(HomeDir(n))
		}
	})
	return real
}

func putSecret(t *testing.T, name, value string) {
	t.Helper()
	argv := []string{"security", "add-generic-password", "-s", "homies-test", "-a", "u", "-w", value}
	if runtime.GOOS == "linux" {
		argv = []string{"sh", "-c", "printf %s " + value + " | secret-tool store --label=x svc homies-test"}
	}
	if out, err := run(t, os.Environ(), "", homiesBin, append([]string{"run", name}, argv...)...); err != nil {
		t.Errorf("store in %s: %v %s", name, err, out)
	}
}

func readSecret() []string {
	if runtime.GOOS == "linux" {
		return []string{"secret-tool", "lookup", "svc", "homies-test"}
	}
	return []string{"security", "find-generic-password", "-s", "homies-test", "-w"}
}

func getSecret(t *testing.T, name string) (string, error) {
	t.Helper()
	return run(t, os.Environ(), "", homiesBin, append([]string{"run", name}, readSecret()...)...)
}

func TestVaultIsolation(t *testing.T) {
	real := vaultContainers(t, "a", "b")
	var wg sync.WaitGroup
	for _, n := range []string{"a", "b"} {
		wg.Go(func() { putSecret(t, n, "secret-"+n) })
	}
	wg.Wait()
	check := func(when string) {
		t.Helper()
		for _, n := range []string{"a", "b"} {
			if got, err := getSecret(t, n); err != nil || got != "secret-"+n {
				t.Errorf("%s: %s reads %q %v", when, n, got, err)
			}
		}
	}
	check("at once")
	if out, err := run(t, append(os.Environ(), "HOME="+real), "", readSecret()[0], readSecret()[1:]...); err == nil {
		t.Errorf("the main terminal sees %q", out)
	}
	mustRun(t, os.Environ(), homiesBin, "stop", "a")
	mustRun(t, os.Environ(), homiesBin, "stop", "b")
	check("after stop")
}

// The first start of b happens inside a. Its password must not end up in a.
func TestVaultNested(t *testing.T) {
	vaultContainers(t, "a", "b")
	mustRun(t, os.Environ(), homiesBin, "run", "a", homiesBin, "run", "b", "true")
	mustRun(t, os.Environ(), homiesBin, "stop", "b")
	putSecret(t, "b", "x")
	if got, _ := getSecret(t, "b"); got != "x" {
		t.Fatalf("got %q", got)
	}
	if got, err := getSecret(t, "a"); err == nil {
		t.Fatalf("a sees %q", got)
	}
}

func TestVaultLostPassword(t *testing.T) {
	real := vaultContainers(t, "a")
	putSecret(t, "a", "x")
	mustRun(t, os.Environ(), homiesBin, "stop", "a")
	home := HomeDir("a")
	vault, passwords := join(home, ".local/share/keyrings/login.keyring"), filepath.Join(filepath.Dir(home), "vault-password")
	if runtime.GOOS == "darwin" {
		vault = join(home, "Library/Keychains/homies.keychain-db")
		mustRun(t, append(os.Environ(), "HOME="+real), "security", "delete-generic-password", "-s", "homies", "-a", home)
	} else {
		if info, err := os.Stat(passwords); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("password file: %v %v", info, err)
		}
		write(t, passwords, "wrong")
		if out, err := run(t, os.Environ(), "", homiesBin, "run", "a", "true"); exitOf(err) != exitRefused {
			t.Errorf("started with a locked keyring: %v %s", err, out)
		}
		mustRun(t, os.Environ(), homiesBin, "stop", "a")
		if err := os.Remove(passwords); err != nil {
			t.Fatal(err)
		}
	}
	before := read(t, vault)
	if out, err := run(t, os.Environ(), "", homiesBin, "run", "a", "true"); exitOf(err) != exitRefused {
		t.Errorf("started without the password: %v %s", err, out)
	}
	if read(t, vault) != before {
		t.Error("the vault was replaced")
	}
}

func TestVaultRemoved(t *testing.T) {
	real := vaultContainers(t, "a")
	putSecret(t, "a", "old")
	if out, err := run(t, os.Environ(), "a\n", homiesBin, "rm", "a"); err != nil {
		t.Fatalf("rm: %v %s", err, out)
	}
	if runtime.GOOS == "darwin" {
		if _, err := run(t, append(os.Environ(), "HOME="+real), "", "security", "find-generic-password", "-s", "homies"); err == nil {
			t.Error("rm left the password in the main keychain")
		}
	}
	mustRun(t, os.Environ(), homiesBin, "new", "a")
	if got, err := getSecret(t, "a"); err == nil {
		t.Fatalf("the new container sees %q", got)
	}
	putSecret(t, "a", "new")
	if got, _ := getSecret(t, "a"); got != "new" {
		t.Fatalf("got %q", got)
	}
}

// Through a shared settings folder, homies would change the default keychain of the main terminal.
func TestVaultBehindLink(t *testing.T) {
	real := vaultContainers(t, "a")
	shares, link := []string{"Library/Preferences", "Library/Preferences/com.apple.security.plist", "Library/Keychains"}, "Library/Preferences"
	if runtime.GOOS == "linux" {
		shares, link = []string{".local", ".local/share", ".local/share/keyrings"}, ".local/share"
	}
	mkdir(t, join(real, link))
	for _, rel := range shares {
		if err := checkShare(real, rel); err == nil {
			t.Errorf("%s can be shared", rel)
		}
	}
	home := HomeDir("a")
	if err := RemoveHome(join(home, link)); err != nil {
		t.Fatal(err)
	}
	mkdir(t, filepath.Dir(join(home, link)))
	if err := os.Symlink(join(real, link), join(home, link)); err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, os.Environ(), "", homiesBin, "run", "a", "true"); exitOf(err) != exitRefused {
		t.Errorf("started: %v %s", err, out)
	}
	if runtime.GOOS == "darwin" {
		if out := mustRun(t, append(os.Environ(), "HOME="+real), "security", "default-keychain"); !strings.Contains(out, "main.keychain-db") {
			t.Errorf("the main default keychain changed to %s", out)
		}
	}
}

func TestVaultWithoutKeyring(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux only")
	}
	containers(t, "a")
	t.Setenv("PATH", t.TempDir())
	if err := OpenVault("a", HomeDir("a")); err != nil {
		t.Fatal(err)
	}
}

// Without the reason, nobody can repair a keyring that does not answer.
func TestVaultErrorHasReason(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux only")
	}
	vaultContainers(t, "a")
	bin := t.TempDir()
	write(t, join(bin, "dbus-send"), "#!/bin/sh\ncase \"$*\" in *NameHasOwner*) echo '   boolean true';; *) echo 'Error the-reason' >&2; exit 1;; esac\n")
	if err := os.Chmod(join(bin, "dbus-send"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	if err := OpenVault("a", HomeDir("a")); err == nil || !strings.Contains(err.Error(), "the-reason") {
		t.Errorf("got %v", err)
	}
}

func TestJavaHome(t *testing.T) {
	real := sandbox(t)
	home := HomeDir("a")
	want := `-Xmx1g "-Duser.home=` + home + `"`
	env, _ := ContainerEnv([]string{"JAVA_TOOL_OPTIONS=-Xmx1g"}, real, "b", &Container{})
	env, _ = ContainerEnv(env, real, "a", &Container{})
	if got, _ := lookupEnv(env, "JAVA_TOOL_OPTIONS"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	java := "/opt/homebrew/opt/openjdk/bin/java"
	if !exists(java) {
		t.Skip("no java")
	}
	if out := mustRun(t, env, java, "-XshowSettings:properties", "-version"); !strings.Contains(out, "user.home = "+home) {
		t.Fatal(out)
	}
}

// Programs written with Apple's own libraries ask the system for the home folder and ignore HOME.
func TestAppleHome(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS only")
	}
	containers(t, "a")
	const js = `ObjC.import("Foundation"); $.NSHomeDirectory().js + "|" + $.NSSearchPathForDirectoriesInDomains($.NSApplicationSupportDirectory, 1, true).js[0].js`
	got := mustRun(t, os.Environ(), homiesBin, "run", "a", "osascript", "-l", "JavaScript", "-e", js)
	home, support, _ := strings.Cut(got[strings.LastIndex(got, "\n")+1:], "|")
	for _, dir := range []string{home, filepath.Dir(filepath.Dir(support))} {
		if info, err := os.Stat(dir); err != nil {
			t.Error(err)
		} else if want, err := os.Stat(HomeDir("a")); err != nil || !os.SameFile(info, want) {
			t.Errorf("home = %s", dir)
		}
	}
}

func TestRuntimeDir(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux only")
	}
	real := sandbox(t)
	env, _ := ContainerEnv([]string{"XDG_RUNTIME_DIR=/run/user/1000", "WAYLAND_DISPLAY=wayland-0", "DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus", "GNOME_KEYRING_CONTROL=/run/user/1000/keyring"}, real, "a", &Container{})
	env, _ = ContainerEnv(env, real, "a", &Container{}) // as after a startup file
	if got, _ := lookupEnv(env, "WAYLAND_DISPLAY"); got != "/run/user/1000/wayland-0" {
		t.Errorf("WAYLAND_DISPLAY = %q", got)
	}
	for _, k := range []string{"XDG_RUNTIME_DIR", "DBUS_SESSION_BUS_ADDRESS"} {
		if got, _ := lookupEnv(env, k); !strings.Contains(got, HomeDir("a")) {
			t.Errorf("%s = %q", k, got)
		}
	}
	if _, ok := lookupEnv(env, "GNOME_KEYRING_CONTROL"); ok {
		t.Error("GNOME_KEYRING_CONTROL survived")
	}
}
