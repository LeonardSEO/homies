package homies

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

const testLink = "https://x.test/?a=1&b=$(touch pwned)'%2B+#f"

func TestBrowserURL(t *testing.T) {
	if got, want := BrowserURL("klant-a", "https://x.test/?a=1&b=2"), "ext+container:name=klant-a&url=https%3A%2F%2Fx.test%2F%3Fa%3D1%26b%3D2"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

// fakeBrowsers makes a folder with stand-ins that write down how they were started, and leaves
// nothing else on PATH: a test must never reach the real browser of this machine.
func fakeBrowsers(t *testing.T, script string) (log string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("not supported on Windows yet")
	}
	dir := t.TempDir()
	log = filepath.Join(dir, "log")
	for _, tool := range []string{"open", "xdg-open", "firefox"} {
		path := filepath.Join(dir, "bin", tool)
		write(t, path, "#!/bin/sh\n/usr/bin/env > '"+log+".env'\n{ echo "+tool+"; printf '[%s]\\n' \"$@\"; } >> '"+log+"'\n"+script+"\n")
		if err := os.Chmod(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", filepath.Join(dir, "bin"))
	return log
}

// firefoxCall is what the stand-ins must have written down for a link.
func firefoxCall(link string) string {
	if runtime.GOOS == "darwin" {
		return "open\n[-a]\n[Firefox]\n[" + link + "]\n"
	}
	return "firefox\n[" + link + "]\n"
}

func TestBrowserLink(t *testing.T) {
	real := containers(t, "a")
	log := fakeBrowsers(t, "")
	t.Setenv("CLIENT_FILE", join(HomeDir("a"), "x"))
	mustRun(t, os.Environ(), homiesBin, "browser", "a", "firefox")
	mustRun(t, os.Environ(), homiesBin, "run", "a", browserTool(), testLink)
	if got, want := read(t, log), firefoxCall(BrowserURL("a", testLink)); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	env := strings.Split(read(t, log+".env"), "\n")
	if home, _ := lookupEnv(env, "HOME"); home != real {
		t.Errorf("Firefox gets HOME=%s", home)
	}
	for _, kv := range env {
		if strings.HasPrefix(kv, "HOMIES_") || strings.HasPrefix(kv, "BROWSER=") || strings.Contains(kv, Root()) {
			t.Errorf("Firefox gets %s from the container", kv)
		}
	}
	// Tools that prefer BROWSER end up in the same place. Every start puts a lost wrapper back.
	os.Remove(log)
	if err := os.Remove(join(HomeDir("a"), ".homies/bin/"+browserTool())); err != nil {
		t.Fatal(err)
	}
	mustRun(t, os.Environ(), homiesBin, "run", "a", "/bin/sh", "-c", `"$BROWSER" HTTP://x.test`)
	if got, want := read(t, log), firefoxCall(BrowserURL("a", "HTTP://x.test")); got != want {
		t.Fatalf("BROWSER: got\n%s\nwant\n%s", got, want)
	}
}

func TestOpenWrapperOnlyURLs(t *testing.T) {
	containers(t, "a")
	// The real xdg-open starts BROWSER itself, which must not come back to the wrapper forever.
	log := fakeBrowsers(t, `[ -z "$BROWSER" ] || "$BROWSER" "$@"`+"\nexit 7")
	mustRun(t, os.Environ(), homiesBin, "browser", "a", "firefox")
	for _, args := range [][]string{
		{"file.pdf"}, {"."}, {"-R", "x"}, {"-a", "App", "my file"}, {"-a", "Google Chrome", "https://x.test"},
		{"--background", "https://x.test"}, {"https://x.test", "https://y.test"}, {"mailto:a@x.test"}, {"", "a b", "*"},
	} {
		os.Remove(log)
		_, err := run(t, os.Environ(), "", homiesBin, append([]string{"run", "a", browserTool()}, args...)...)
		if want := browserTool() + "\n[" + strings.Join(args, "]\n[") + "]\n"; exitOf(err) != 7 || read(t, log) != want {
			t.Errorf("%q: %v\n%s", args, err, read(t, log))
		}
	}
}

func TestBrowserFails(t *testing.T) {
	containers(t, "a")
	log := fakeBrowsers(t, "echo noise >&2; exit 1")
	mustRun(t, os.Environ(), homiesBin, "browser", "a", "firefox")
	check := func(what string) {
		t.Helper()
		out, err := run(t, os.Environ(), "", homiesBin, "run", "a", browserTool(), testLink)
		if exitOf(err) != exitRefused || !strings.Contains(out, "Firefox") || !strings.HasSuffix(out, "\n"+testLink) {
			t.Errorf("%s: %v %s", what, err, out)
		}
	}
	check("cannot start")
	if got := read(t, log); got != firefoxCall(BrowserURL("a", testLink)) {
		t.Errorf("tried something else after Firefox: %s", got)
	}
	t.Setenv("PATH", t.TempDir())
	check("not installed")
}

// On Linux the first Firefox stays in the foreground, and gh waits for xdg-open.
func TestBrowserDoesNotWait(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only on Linux")
	}
	containers(t, "a")
	fakeBrowsers(t, "exec /bin/sleep 12")
	mustRun(t, os.Environ(), homiesBin, "browser", "a", "firefox")
	start := time.Now()
	mustRun(t, os.Environ(), homiesBin, "run", "a", "xdg-open", testLink)
	if d := time.Since(start); d > 8*time.Second {
		t.Fatalf("waited %s for Firefox", d)
	}
}

func TestBrowserSwitch(t *testing.T) {
	real := containers(t, "a", "b")
	log := fakeBrowsers(t, "")
	wrapper := join(HomeDir("a"), ".homies/bin/"+browserTool())
	show := []string{"/bin/sh", "-c", `echo "@$BROWSER@"`}
	browser := func(want string, args ...string) {
		t.Helper()
		if out := mustRun(t, os.Environ(), homiesBin, append(append([]string{"run"}, args...), show...)...); out != "@"+want+"@" {
			t.Errorf("BROWSER = %s, want %s", out, want)
		}
	}
	browser("", "a")
	t.Setenv("BROWSER", "mine")
	browser("mine", "a")
	if exists(wrapper) {
		t.Fatal("on by default")
	}
	for _, bad := range [][]string{{"a", "chrome"}, {"a", ""}, {"nobody", "firefox"}} {
		if _, err := run(t, os.Environ(), "", homiesBin, "browser", bad[0], bad[1]); exitOf(err) != exitRefused {
			t.Errorf("%q accepted", bad)
		}
	}
	mustRun(t, os.Environ(), homiesBin, "browser", "a", "firefox")
	if !exists(wrapper) {
		t.Fatal("no wrapper")
	}
	browser(browserTool(), "a")
	browser("", "a", homiesBin, "run", "b")
	mustRun(t, os.Environ(), homiesBin, "run", "a", homiesBin, "run", "b", browserTool(), testLink)
	if got, want := read(t, log), browserTool()+"\n["+testLink+"]\n"; got != want {
		t.Errorf("b uses the choice of a: %s", got)
	}

	// A shell that is still open after switching back.
	open, _ := ContainerEnv(os.Environ(), real, "a", &Container{Browser: "firefox"})
	mustRun(t, os.Environ(), homiesBin, "browser", "a", "default")
	if exists(wrapper) {
		t.Fatal("the wrapper is still there")
	}
	if out := mustRun(t, open, homiesBin, "reapply", "sh"); !slices.Contains(strings.Split(out, "\n"), "unset BROWSER") {
		t.Errorf("BROWSER stays: %s", out)
	}
	browser("mine", "a")
}

// When homies is moved or upgraded, a link must not reach the default browser.
func TestBrowserWithoutHomies(t *testing.T) {
	real := sandbox(t)
	c := &Container{Browser: "firefox"}
	home := build(t, real, c)
	log := fakeBrowsers(t, "")
	old := homiesBin
	defer func() { homiesBin = old }()
	homiesBin = filepath.Join(t.TempDir(), "gone")
	if err := SetupBrowser(home, c); err != nil {
		t.Fatal(err)
	}
	env, _ := ContainerEnv(os.Environ(), real, "a", c)
	if out, err := run(t, env, "", "/bin/sh", "-c", browserTool()+" https://x.test"); err == nil || exists(log) {
		t.Fatalf("fell through to the default browser: %v %s", err, out)
	}
}
