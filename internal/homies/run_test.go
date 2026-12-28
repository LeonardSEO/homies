package homies

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// containers creates containers in a throwaway home and returns that home.
func containers(t *testing.T, names ...string) string {
	t.Helper()
	real := sandbox(t)
	t.Setenv("HOMIES_ALLOW_SHARED_LOGINS", "1")
	for _, n := range names {
		mustRun(t, os.Environ(), homiesBin, "new", n)
	}
	return real
}

func showHome() []string {
	if runtime.GOOS == "windows" {
		return []string{"cmd", "/d", "/c", "echo %USERPROFILE%"}
	}
	return []string{"sh", "-c", `echo "$HOME"`}
}

func homies(args ...string) []string { return append([]string{homiesBin}, args...) }

func TestRunExitCodeAndStdin(t *testing.T) {
	containers(t, "a")
	argv := []string{"sh", "-c", "cat; exit 7"}
	if runtime.GOOS == "windows" {
		argv = []string{"cmd", "/d", "/c", "findstr . & exit 7"}
	}
	out, err := run(t, os.Environ(), "hello\n", homiesBin, append([]string{"run", "a", "--"}, argv...)...)
	if code := exitOf(err); code != 7 || out != "hello" {
		t.Fatalf("exit %d, output %q", code, out)
	}
	for name, want := range map[string]int{"a": 127, "nobody": exitRefused} {
		if _, err := run(t, os.Environ(), "", homiesBin, "run", name, "no-such-command-x"); exitOf(err) != want {
			t.Errorf("%s: %v, want exit %d", name, err, want)
		}
	}
}

func exitOf(err error) int {
	var e interface{ ExitCode() int }
	if errors.As(err, &e) {
		return e.ExitCode()
	}
	return 0
}

func TestRunGrandchild(t *testing.T) {
	containers(t, "a")
	argv := []string{"sh", "-c", `sh -c 'sh -c "echo \$HOME"'`}
	if runtime.GOOS == "windows" {
		argv = []string{"cmd", "/d", "/c", "cmd", "/d", "/c", "cmd", "/d", "/c", "set", "USERPROFILE"} // echo would be filled in by the first cmd
	}
	if got := mustRun(t, os.Environ(), homiesBin, append([]string{"run", "a"}, argv...)...); strings.TrimPrefix(got, "USERPROFILE=") != HomeDir("a") {
		t.Fatalf("home = %q", got)
	}
}

func TestRunParallel(t *testing.T) {
	containers(t, "a", "b")
	var wg sync.WaitGroup
	for i := range 20 {
		name := []string{"a", "b"}[i%2]
		wg.Go(func() {
			out, err := run(t, os.Environ(), "", homiesBin, append([]string{"run", name}, showHome()...)...)
			if err != nil || out != HomeDir(name) {
				t.Errorf("%s: %q %v", name, out, err)
			}
		})
	}
	wg.Wait()
}

// The container has an empty folder, and the main home gets one with the same name later.
func TestRunParallelShare(t *testing.T) {
	real := containers(t, "a")
	for i := range 40 {
		write(t, join(real, fmt.Sprintf("Later%d/f", i)), "x")
		mkdir(t, join(HomeDir("a"), fmt.Sprintf("Later%d", i)))
	}
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if out, err := run(t, os.Environ(), "", homiesBin, append([]string{"run", "a"}, showHome()...)...); err != nil {
				t.Errorf("%v %s", err, out)
			}
		})
	}
	wg.Wait()
	for i := range 40 {
		if !exists(join(HomeDir("a"), fmt.Sprintf("Later%d/f", i))) || !exists(join(real, fmt.Sprintf("Later%d/f", i))) {
			t.Errorf("Later%d is not shared or lost its file", i)
		}
	}
}

func TestRunVaultFailure(t *testing.T) {
	real := containers(t, "a")
	marker := filepath.Join(real, "started")
	old := openVault
	defer func() { openVault = old }()
	openVault = func(string, string) error { return errors.New("locked") }
	touch := []string{"sh", "-c", "echo x > '" + marker + "'"}
	if runtime.GOOS == "windows" {
		touch = []string{"cmd", "/d", "/c", "echo x > " + marker}
	}
	if err := Run("a", touch); err == nil || err.Error() != "locked" {
		t.Fatalf("err = %v", err)
	}
	if exists(marker) {
		t.Fatal("the command started")
	}
	if runtime.GOOS == "windows" {
		t.Setenv("HOMIES_ALLOW_SHARED_LOGINS", "")
		if _, err := run(t, os.Environ(), "", homiesBin, append([]string{"run", "a"}, touch...)...); exitOf(err) != exitRefused || exists(marker) {
			t.Fatalf("started with a shared Credential Manager: %v", err)
		}
	}
}

func TestRunNested(t *testing.T) {
	real := containers(t, "a", "b")
	write(t, join(HomeDir("a"), "only-in-a/f"), "x")
	args := append([]string{"run", "a"}, append(homies("run", "b"), showHome()...)...)
	if got := mustRun(t, os.Environ(), homiesBin, args...); got != HomeDir("b") {
		t.Fatalf("home = %q", got)
	}
	if exists(join(HomeDir("b"), "only-in-a")) {
		t.Fatal("b was built from the home of a")
	}
	write(t, join(real, "Later/f"), "x")
	mustRun(t, os.Environ(), homiesBin, args...)
	if !exists(join(HomeDir("b"), "Later/f")) {
		t.Fatal("a new folder in the main home did not arrive")
	}
}

func TestEnter(t *testing.T) {
	real := containers(t, "a")
	env, stdin := os.Environ(), "echo \"@$HOME@$GH_TOKEN@\"\nexit 5\n"
	want, args := "@"+HomeDir("a")+"@@", []string{"enter", "a"}
	if runtime.GOOS == "windows" {
		stdin, want = "Write-Output \"@$env:USERPROFILE@$env:GH_TOKEN@\"\nexit 5\n", "@"+HomeDir("a")+"@@"
	} else {
		// A real ZDOTDIR must not lead zsh around the container's startup files.
		write(t, join(real, "dots/.zshenv"), "export GH_TOKEN=leak\n")
		write(t, join(real, "dots/.zshrc"), "export GH_TOKEN=leak\n")
		sh := "/bin/bash"
		if exists("/bin/zsh") {
			sh = "/bin/zsh"
		}
		env = append(env, "SHELL="+sh, "ZDOTDIR="+join(real, "dots"), "BASH_ENV="+join(real, "dots/.zshrc"))
	}
	out, err := run(t, append(env, "GH_TOKEN=leak"), stdin, homiesBin, args...)
	if !strings.Contains(out, want) || exitOf(err) != 5 {
		t.Fatalf("%v\n%s", err, out)
	}
}
