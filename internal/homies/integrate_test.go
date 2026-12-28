//go:build !windows

package homies

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A startup file that replaces the shell, as in "exec fish", skips the lines that restore the container.
func TestExecInStartupFile(t *testing.T) {
	real := containers(t, "a")
	home := HomeDir("a")
	const show = `echo "@$HOME|$GH_TOKEN|@"`
	for _, next := range []string{"zsh", "bash", "fish"} {
		path, err := exec.LookPath(next)
		if err != nil {
			t.Logf("%s not installed", next)
			continue
		}
		line := func(sh string) string { return `eval "$('` + homiesBin + `' hook ` + sh + `)"` + "\n" }
		write(t, join(real, ".zshenv"), line("zsh"))
		write(t, join(real, ".config/fish/config.fish"), "set -gx GH_TOKEN leak\n'"+homiesBin+"' hook fish | source\n")
		write(t, join(real, ".bashrc"), line("bash")+"export GH_TOKEN=leak\nif [ -z \"$DONE\" ]; then export DONE=1; exec '"+path+"' -i; fi\n")
		out, _ := run(t, os.Environ(), show+"\nexit\n", homiesBin, "run", "a", "bash", "-i")
		if !strings.Contains(out, "@"+home+"||@") {
			t.Errorf("exec %s: %s", next, out)
		}
	}
}

func TestHistoryStaysInContainer(t *testing.T) {
	real := containers(t, "a")
	for _, sh := range []string{"bash", "zsh"} {
		if _, err := exec.LookPath(sh); err != nil {
			continue
		}
		write(t, join(real, "."+sh+"rc"), "HISTFILE=\"$HOME/."+sh+"_history\"\n")
		out := mustRun(t, os.Environ(), homiesBin, "run", "a", sh, "-ic", `echo "@$HISTFILE@"`)
		if want := "@" + filepath.Join(HomeDir("a"), "."+sh+"_history") + "@"; !strings.Contains(out, want) {
			t.Errorf("%s: %s", sh, out)
		}
	}
}

// Containers made by an older homies must also get repairs in the startup code.
func TestStartupCodeIsRefreshed(t *testing.T) {
	real := sandbox(t)
	home := build(t, real, &Container{})
	code := join(home, ".homies/shell/zshrc")
	want := read(t, code)
	write(t, code, "old\n")
	write(t, join(home, ".zshrc"), read(t, join(home, ".zshrc"))+"# mine\n")
	build(t, real, &Container{})
	if read(t, code) != want {
		t.Error("the startup code is not refreshed")
	}
	if !strings.Contains(read(t, join(home, ".zshrc")), "# mine") {
		t.Error("the user's own line is gone")
	}
}

func TestEnvConfigInSharedFolder(t *testing.T) {
	real := sandbox(t)
	in := map[string]string{"GH_CONFIG_DIR": "dotfiles/gh", "NPM_CONFIG_USERCONFIG": "dotfiles/npmrc", "NETRC": "dotfiles/netrc", "PIP_CONFIG_FILE": "dotfiles/pip.conf"}
	keep := map[string]string{"GOPATH": "go", "PKG_CONFIG_PATH": "opt/lib/pkgconfig", "PROJECT": "Developer/p"}
	var env []string
	for _, m := range []map[string]string{in, keep} {
		for k, v := range m {
			env = append(env, k+"="+join(real, v))
		}
	}
	out, _ := ContainerEnv(env, real, "a", &Container{})
	for k := range in {
		if v, ok := lookupEnv(out, k); ok {
			t.Errorf("%s survived: %s", k, v)
		}
	}
	for k := range keep {
		if _, ok := lookupEnv(out, k); !ok {
			t.Errorf("%s is gone", k)
		}
	}
}
