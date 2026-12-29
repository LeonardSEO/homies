package homies

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "homies-bin")
	if err != nil {
		panic(err)
	}
	homiesBin = filepath.Join(dir, "homies.exe")
	if out, err := exec.Command("go", "build", "-o", homiesBin, "../..").CombinedOutput(); err != nil {
		panic(string(out))
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// sandbox points homies at a throwaway real home and returns it.
func sandbox(t *testing.T) string {
	t.Helper()
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	real := filepath.Join(tmp, "real")
	mkdir(t, real)
	t.Setenv("HOMIES_REAL_HOME", real)
	t.Setenv("HOMIES_ROOT", filepath.Join(real, ".homies"))
	t.Setenv("HOMIES_CONTAINER", "")
	if runtime.GOOS == "darwin" {
		// A main keychain of its own, so no test can reach the user's.
		mkdir(t, filepath.Join(real, "Library/Keychains"))
		mkdir(t, filepath.Join(real, "Library/Preferences"))
		env, k := append(os.Environ(), "HOME="+real), filepath.Join(real, "Library/Keychains/main.keychain-db")
		mustRun(t, env, "security", "create-keychain", "-p", "main", k)
		mustRun(t, env, "security", "set-keychain-settings", k)
		mustRun(t, env, "security", "list-keychains", "-d", "user", "-s", k)
		mustRun(t, env, "security", "default-keychain", "-d", "user", "-s", k)
	}
	return real
}

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	mkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func build(t *testing.T, real string, c *Container) string {
	t.Helper()
	home := HomeDir("a")
	if err := BuildHome(real, home, c); err != nil {
		t.Fatal(err)
	}
	return home
}

// run executes a command with a time limit and returns its combined output.
func run(t *testing.T, env []string, stdin, name string, args ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env, cmd.Stdin = env, strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func mustRun(t *testing.T, env []string, name string, args ...string) string {
	t.Helper()
	out, err := run(t, env, "", name, args...)
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
	return out
}

func TestCommands(t *testing.T) {
	real := sandbox(t)
	work := filepath.Join(real, "work")
	write(t, filepath.Join(work, "keep.txt"), "x")
	env := os.Environ()
	mustRun(t, env, homiesBin, "new", "client-a", "--color", "blue")
	if out, err := run(t, env, "", homiesBin, "new", "client-a"); err == nil {
		t.Fatalf("duplicate name accepted: %s", out)
	}
	for _, bad := range []string{"../x", "Client A", "", "config.json"} {
		if _, err := run(t, env, "", homiesBin, "new", bad); err == nil {
			t.Errorf("name %q accepted", bad)
		}
	}
	mustRun(t, env, homiesBin, "bind", "client-a", work)
	if out := mustRun(t, env, homiesBin, "ls"); !strings.Contains(out, "client-a") || !strings.Contains(out, work) {
		t.Fatalf("ls: %s", out)
	}
	mustRun(t, env, homiesBin, "new", "client-b")
	mustRun(t, env, homiesBin, "bind", "client-b", work)
	s, err := Load()
	if err != nil || len(s.Containers["client-a"].Dirs) != 0 || len(s.Containers["client-b"].Dirs) != 1 {
		t.Fatalf("binding did not move: %+v %v", s, err)
	}
	mustRun(t, env, homiesBin, "unbind", work)
	write(t, filepath.Join(real, ".sometool", "data"), "x")
	mustRun(t, env, homiesBin, "share", "client-a", filepath.Join(real, ".sometool"))
	if !exists(filepath.Join(HomeDir("client-a"), ".sometool", "data")) {
		t.Fatal("shared path missing")
	}
	if _, err := run(t, env, "wrong\n", homiesBin, "rm", "client-a"); err == nil || !exists(HomeDir("client-a")) {
		t.Fatal("rm went ahead without the right name")
	}
	if out, err := run(t, env, "client-a\n", homiesBin, "rm", "client-a"); err != nil {
		t.Fatalf("rm: %v %s", err, out)
	}
	if exists(HomeDir("client-a")) || !exists(filepath.Join(work, "keep.txt")) || !exists(filepath.Join(real, ".sometool", "data")) {
		t.Fatal("rm removed too little or too much")
	}
}

func TestNewRefusesHomePathWithDoubleQuote(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not allow a double quote in a path component")
	}
	for _, test := range []struct {
		name       string
		quotedHome bool
	}{
		{name: "real home", quotedHome: true},
		{name: "HOMIES_ROOT"},
	} {
		t.Run(test.name, func(t *testing.T) {
			real := sandbox(t)
			if test.quotedHome {
				quoted := filepath.Join(filepath.Dir(real), `real"quoted`)
				mkdir(t, quoted)
				t.Setenv("HOMIES_REAL_HOME", quoted)
				t.Setenv("HOMIES_ROOT", "")
			} else {
				t.Setenv("HOMIES_ROOT", filepath.Join(real, `root"quoted`))
			}

			out, err := run(t, os.Environ(), "", homiesBin, "new", "client-a")
			if code := exitOf(err); code != exitRefused {
				t.Fatalf("exit %d, output %q; want %d", code, out, exitRefused)
			}
			if !strings.Contains(out, "double quote") {
				t.Fatalf("error does not explain the unsupported path: %q", out)
			}
			if exists(HomeDir("client-a")) {
				t.Fatal("created a home despite refusing the path")
			}
		})
	}
}

// Two terminals can change the settings at the same moment.
func TestParallelChanges(t *testing.T) {
	sandbox(t)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			if out, err := run(t, os.Environ(), "", homiesBin, "new", fmt.Sprintf("c%d", i)); err != nil {
				t.Errorf("new: %v %s", err, out)
			}
		})
	}
	wg.Wait()
	if s, err := Load(); err != nil || len(s.Containers) != 8 {
		t.Fatalf("%d of 8 containers left, %v", len(s.Containers), err)
	}
}

func TestVersion(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "homies.exe")
	mustRun(t, os.Environ(), "go", "build", "-ldflags", "-X main.version=1.2.3", "-o", bin, "../..")
	if out := mustRun(t, os.Environ(), bin, "--version"); out != "homies 1.2.3" {
		t.Errorf("release build: %q", out)
	}
	if out := mustRun(t, os.Environ(), homiesBin, "--version"); !strings.HasPrefix(out, "homies ") {
		t.Errorf("local build: %q", out)
	}
}
