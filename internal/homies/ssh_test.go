package homies

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestSSHIsolated(t *testing.T) {
	if _, err := exec.LookPath("ssh"); err != nil {
		t.Skip("no ssh")
	}
	real := containers(t, "a")
	env := append(os.Environ(), "SSH_AUTH_SOCK="+join(real, "agent"))
	home := filepath.ToSlash(HomeDir("a"))
	out := mustRun(t, env, homiesBin, "run", "a", "ssh", "-G", "github.com")
	got := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		k, v, _ := strings.Cut(strings.TrimSpace(line), " ")
		got[k] += strings.Trim(v, `"`) + ";"
	}
	for k, want := range map[string]string{
		"identityfile": home + "/.ssh/id_ed25519;", "userknownhostsfile": home + "/.ssh/known_hosts;", "identityagent": "none;", "identitiesonly": "yes;",
	} {
		if got[k] != want {
			t.Errorf("%s = %q, want %q", k, got[k], want)
		}
	}
	write(t, join(HomeDir("a"), ".ssh/config"), "Host work\n\tUser client\n")
	sshs := []string{"ssh"}
	if native := join(os.Getenv("SYSTEMROOT"), "System32/OpenSSH/ssh.exe"); runtime.GOOS == "windows" && exists(native) {
		sshs = append(sshs, native) // Windows has two kinds of ssh, and each reads paths its own way
	}
	for _, ssh := range sshs {
		if out := mustRun(t, env, homiesBin, "run", "a", ssh, "-F", sshConfig(HomeDir("a")), "-G", "work"); !strings.Contains(out, "user client") {
			t.Errorf("%s ignores the container's own ssh config", ssh)
		}
	}
	for _, tool := range []string{"scp", "sftp"} {
		if out, _ := run(t, env, "", homiesBin, "run", "a", tool, "-v", "-o", "BatchMode=yes", "-P", "1", "127.0.0.1:x", "."); !strings.Contains(strings.ReplaceAll(filepath.ToSlash(out), "//", "/"), ".homies/ssh_config") {
			t.Errorf("%s does not use the container config: %s", tool, out)
		}
	}
	if _, err := run(t, env, "", homiesBin, "run", "a", "ssh-keygen", "-t", "ed25519"); exitOf(err) != exitRefused {
		t.Errorf("ssh-keygen may write to the real home: %v", err)
	}
}

// When homies is moved or upgraded, ssh must stop instead of falling through to the main terminal's ssh.
func TestSSHWithoutHomies(t *testing.T) {
	real := sandbox(t)
	home := build(t, real, &Container{})
	old := homiesBin
	defer func() { homiesBin = old }()
	homiesBin = filepath.Join(t.TempDir(), "it's homies.exe")
	if err := copyFile(old, homiesBin); err != nil {
		t.Fatal(err)
	}
	if err := SetupSSH(home); err != nil {
		t.Fatal(err)
	}
	env, _ := ContainerEnv(os.Environ(), real, "a", &Container{})
	argv := []string{"sh", "-c", "ssh -G github.com"}
	if runtime.GOOS == "windows" {
		argv = []string{"cmd", "/d", "/c", "ssh -G github.com"}
	}
	if out := mustRun(t, env, argv[0], argv[1:]...); !strings.Contains(out, "identityagent none") {
		t.Fatalf("the wrapper does not work: %s", out)
	}
	if err := os.Remove(homiesBin); err != nil {
		t.Fatal(err)
	}
	if out, _ := run(t, env, "", argv[0], argv[1:]...); strings.Contains(out, "identityfile") && !strings.Contains(out, "identityagent none") {
		t.Fatalf("fell through to the ssh of the main terminal:\n%s", out)
	}
}

// With a changed HOMIES_ROOT, the wrapper must not find itself again and again.
func TestSSHOtherRoot(t *testing.T) {
	if _, err := exec.LookPath("ssh"); err != nil {
		t.Skip("no ssh")
	}
	containers(t, "a")
	mustRun(t, os.Environ(), homiesBin, "run", "a", "ssh", "-V") // creates the wrapper
	t.Setenv("PATH", binDir(HomeDir("a"))+string(os.PathListSeparator)+os.Getenv("PATH"))
	wrapper := filepath.Dir(binDir(HomeDir("a")))
	t.Setenv("HOMIES_ROOT", t.TempDir())
	if path, err := realTool("ssh", HomeDir("a")); err != nil || strings.HasPrefix(path, wrapper) {
		t.Errorf("found %s %v", path, err)
	}
}

func TestSSHKey(t *testing.T) {
	containers(t, "a", "b")
	key := mustRun(t, os.Environ(), homiesBin, "ssh-key", "a")
	if !strings.HasPrefix(key, "ssh-ed25519 ") || mustRun(t, os.Environ(), homiesBin, "ssh-key", "a") != key {
		t.Fatalf("key = %q", key)
	}
	if mustRun(t, os.Environ(), homiesBin, "ssh-key", "b") == key {
		t.Fatal("two containers share a key")
	}
}

func TestGitSSH(t *testing.T) {
	real := sandbox(t)
	env, _ := ContainerEnv([]string{"GIT_SSH_COMMAND=ssh -i " + join(real, ".ssh/main")}, real, "a", &Container{})
	got, _ := lookupEnv(env, "GIT_SSH_COMMAND")
	if want := "ssh -F '" + filepath.ToSlash(sshConfig(HomeDir("a"))) + "'"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// A real SSH server accepts the key in the main agent. The container must not get in with it.
func TestSSHServer(t *testing.T) {
	const sshd = "/usr/sbin/sshd"
	if os.Getenv("CI") == "" || runtime.GOOS == "windows" || !exists(sshd) {
		t.Skip("needs a throwaway machine with sshd")
	}
	real := containers(t, "a", "b")
	dir := t.TempDir()
	for _, k := range []string{"host", "main"} {
		mustRun(t, os.Environ(), "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", filepath.Join(dir, k))
	}
	allowed := filepath.Join(dir, "allowed")
	write(t, allowed, read(t, filepath.Join(dir, "main.pub")))
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := fmt.Sprint(l.Addr().(*net.TCPAddr).Port)
	l.Close()
	write(t, filepath.Join(dir, "sshd_config"), fmt.Sprintf("Port %s\nListenAddress 127.0.0.1\nHostKey %s/host\nAuthorizedKeysFile %s\nStrictModes no\nPasswordAuthentication no\nKbdInteractiveAuthentication no\nPidFile none\n", port, dir, allowed))
	server := exec.Command(sshd, "-D", "-e", "-f", filepath.Join(dir, "sshd_config"))
	var log strings.Builder
	server.Stderr = &log
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		server.Process.Kill()
		server.Wait()
		if t.Failed() {
			t.Log(log.String())
		}
	}()
	sockDir, err := os.MkdirTemp("/tmp", "homies") // socket paths have a short limit
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(sockDir)
	sock := filepath.Join(sockDir, "agent")
	agent := exec.Command("ssh-agent", "-D", "-a", sock)
	if err := agent.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { agent.Process.Kill(); agent.Wait() }()
	for range 100 {
		if c, err := net.Dial("tcp", "127.0.0.1:"+port); err == nil {
			c.Close()
			if exists(sock) {
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	env := append(os.Environ(), "SSH_AUTH_SOCK="+sock)
	mustRun(t, env, "ssh-add", "-q", filepath.Join(dir, "main"))
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	login := []string{"-p", port, "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=no", me.Username + "@127.0.0.1"}
	mustRun(t, env, "ssh", append(append([]string{"-F", "/dev/null", "-o", "UserKnownHostsFile=/dev/null"}, login...), "true")...)

	repo := filepath.Join(real, "repo")
	mustRun(t, env, "git", "init", "-q", "--bare", repo)
	write(t, join(real, ".gitconfig"), "[core]\n\tsshCommand = ssh -F /dev/null -o UserKnownHostsFile=/dev/null\n")
	inA := append([]string{"run", "a", "ssh"}, append(login, "true")...)
	push := []string{"run", "a", "git", "ls-remote", fmt.Sprintf("ssh://%s@127.0.0.1:%s%s", me.Username, port, repo)}
	if out, err := run(t, env, "", homiesBin, inA...); err == nil || !strings.Contains(out, "Permission denied") {
		t.Fatalf("ssh got in with the main key: %v %s", err, out)
	}
	if out, err := run(t, env, "", homiesBin, push...); err == nil || !strings.Contains(out, "Permission denied") {
		t.Fatalf("git got in with the main key: %v %s", err, out)
	}
	write(t, allowed, mustRun(t, env, homiesBin, "ssh-key", "a")+"\n")
	mustRun(t, env, homiesBin, inA...)
	mustRun(t, env, homiesBin, push...)
	mustRun(t, env, homiesBin, "ssh-key", "b")
	inB := append([]string{"run", "b"}, inA[2:]...)
	push[1] = "b"
	if out, err := run(t, env, "", homiesBin, inB...); err == nil || !strings.Contains(out, "Permission denied") {
		t.Fatalf("b got in with the key of a: %v %s", err, out)
	}
	if out, err := run(t, env, "", homiesBin, push...); err == nil || !strings.Contains(out, "Permission denied") {
		t.Fatalf("b opened the private repository of a: %v %s", err, out)
	}
}
