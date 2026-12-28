//go:build !windows

package homies

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

const hookPath = "/usr/bin:/bin:/usr/sbin:/sbin"

// hookShells runs f for every installed shell, in a main home whose startup files load the hook.
// The containers a and b are bound to w/a and w/b.
func hookShells(t *testing.T, f func(t *testing.T, h *hooked)) {
	for _, sh := range []string{"zsh", "bash", "fish"} {
		t.Run(sh, func(t *testing.T) {
			path, err := exec.LookPath(sh)
			if err != nil {
				t.Skip("not installed")
			}
			real := containers(t, "a", "b")
			h := &hooked{t: t, sh: sh, path: path, real: real, a: join(real, "w/a"), b: join(real, "w/b"), out: join(real, "out")}
			for _, d := range []string{h.a + "/sub", h.b, h.out, join(real, "tmp")} {
				mkdir(t, d)
			}
			mustRun(t, os.Environ(), homiesBin, "bind", "a", h.a)
			mustRun(t, os.Environ(), homiesBin, "bind", "b", h.b)
			t.Cleanup(func() { StopVault(HomeDir("a")); StopVault(HomeDir("b")) })
			for _, home := range []string{real, HomeDir("a"), HomeDir("b")} {
				mkdir(t, join(home, ".cache/fish/generated_completions")) // or fish fills it in the background
			}
			h.rc("")
			h.env = []string{"HOME=" + real, "PATH=" + hookPath, "HOMIES_REAL_HOME=" + real, "HOMIES_ROOT=" + Root(), "TERM=xterm-256color",
				"TMPDIR=" + join(real, "tmp"), "BASH_ENV=" + join(real, ".bash_env"), "SHELL=" + path, "skip_global_compinit=1", // or zsh on Ubuntu can stop with a question
				"GH_TOKEN=main'\n$(x)", "EMPTY_TOKEN=", "CODEX_HOME=" + join(real, ".codex"), "PLAIN=1"}
			f(t, h)
		})
	}
}

type hooked struct {
	t                         *testing.T
	sh, path, real, a, b, out string
	env                       []string
}

// rc writes startup files with the hook first and extra after it. In fish the hook must come last.
func (h *hooked) rc(extra string) {
	line := fmt.Sprintf("eval \"$('%s' hook %s)\"\n", homiesBin, h.sh)
	files := map[string][]string{"zsh": {".zshenv"}, "bash": {".bashrc", ".bash_env", ".bash_profile"}}[h.sh]
	for _, f := range files {
		write(h.t, join(h.real, f), line+extra)
	}
	switch h.sh {
	case "zsh":
		for _, f := range []string{".zprofile", ".zshrc", ".zlogin"} {
			write(h.t, join(h.real, f), extra)
		}
	case "fish":
		write(h.t, join(h.real, ".config/fish/config.fish"), extra+"\n"+homiesBin+" hook fish | source\n")
	}
}

func (h *hooked) in(dir string, env []string, stdin string, args ...string) string {
	h.t.Helper()
	argv := append([]string{"-c", `cd "$1" && shift && exec "$@"`, "sh", dir}, args...)
	out, err := run(h.t, env, stdin, "/bin/sh", argv...)
	if err != nil {
		h.t.Errorf("%q: %v\n%s", args, err, out)
	}
	return out + "\n"
}

// c runs a script the way a coding agent does.
func (h *hooked) c(dir, script string) string {
	h.t.Helper()
	return h.in(dir, h.env, "", h.path, "-c", script)
}

// interactive types lines into a shell with a real terminal, each when the shell is quiet.
func (h *hooked) interactive(dir string, lines ...string) string {
	h.t.Helper()
	argv := []string{"script", "-q", "/dev/null", h.path, "-i"}
	if runtime.GOOS == "linux" {
		argv = []string{"script", "-qec", h.path + " -i", "/dev/null"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	out := filepath.Join(h.t.TempDir(), "out")
	f, err := os.Create(out)
	if err != nil {
		h.t.Fatal(err)
	}
	defer f.Close()
	// Linux starts the command through SHELL. That shell must not open the container first.
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = dir, append(slices.Clone(h.env), "PWD="+dir, "SHELL=/bin/sh"), f, f
	in, err := cmd.StdinPipe()
	if err != nil {
		h.t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		h.t.Fatal(err)
	}
	go func() { // fish asks the terminal who it is and waits for the answer
		for answered := 0; ctx.Err() == nil; time.Sleep(50 * time.Millisecond) {
			b, _ := os.ReadFile(out)
			for asked := len(deviceQuery.FindAll(b, -1)); answered < asked; answered++ {
				fmt.Fprint(in, "\x1b[?62c")
			}
		}
	}()
	for _, line := range append(lines, "exit") {
		for old := ""; ; {
			time.Sleep(400 * time.Millisecond)
			now := read(h.t, out)
			if now != "" && now == old || ctx.Err() != nil {
				break
			}
			old = now
		}
		fmt.Fprint(in, line+"\n")
	}
	if err := cmd.Wait(); err != nil {
		h.t.Logf("%v", err)
	}
	return strings.ReplaceAll(read(h.t, out), "\r", "")
}

func (h *hooked) has(out string, want ...string) {
	h.t.Helper()
	for _, w := range want {
		if !strings.Contains(out, w) {
			h.t.Errorf("%q is missing in:\n%s", w, out)
		}
	}
}

func (h *hooked) hasNot(out string, bad ...string) {
	h.t.Helper()
	for _, w := range bad {
		if strings.Contains(out, w) {
			h.t.Errorf("%q should not be in:\n%s", w, out)
		}
	}
}

var deviceQuery = regexp.MustCompile(`\x1b\[0?c`)

var ansi = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]`)

// A shell opened with "homies enter" stays in its container, so its prompt must say which one that is.
func TestEnterPrompt(t *testing.T) {
	hookShells(t, func(t *testing.T, h *hooked) {
		out := h.interactive(h.out, "env SHELL='"+h.path+"' '"+homiesBin+"' enter a", "cd '"+h.b+"'", "echo IN''SIDE", "exit", "echo OUT''SIDE")
		_, in, _ := strings.Cut(out, "You are now in a.")
		in, after, _ := strings.Cut(ansi.ReplaceAllString(in, ""), "INSIDE")
		if n := strings.Count(in, "[a]"); n < 2 {
			t.Errorf("%d marked prompts", n)
		}
		_, after, _ = strings.Cut(after, "OUTSIDE")
		h.hasNot(in, "[a] [a]", "[b]")
		h.hasNot(after, "[a]")
	})
}

func TestHookEnter(t *testing.T) {
	hookShells(t, func(t *testing.T, h *hooked) {
		home := HomeDir("a")
		for _, dir := range []string{h.a, h.a + "/sub"} {
			out := h.c(h.out, "cd '"+dir+"' && env")
			h.has(out, "HOME="+home+"\n", "HOMIES_CONTAINER=a\n", "GIT_SSH_COMMAND=", "PLAIN=1", "PATH="+binDir(home)+":")
			h.hasNot(out, "GH_TOKEN", "CODEX_HOME", "BASH_ENV", "main'", "_homies", "HOMIES_HOOK")
		}
		s, _ := Load()
		s.Containers["a"].Color = "orange"
		if err := s.Save(); err != nil {
			t.Fatal(err)
		}
		out := h.interactive(h.out, "echo [$HOMIES_CONTAINER]x", "cd '"+h.a+"'", "echo y[$HOMIES_CONTAINER]")
		_, after, _ := strings.Cut(out, "]x")
		h.has(after, "[a]", "38;5;208", "y[a]")
	})
}

func envLines(out string) []string {
	lines := strings.Split(out, "\n")
	lines = slices.DeleteFunc(lines, func(l string) bool {
		return strings.HasPrefix(l, "_=") || strings.HasPrefix(l, "PWD=") || strings.HasPrefix(l, "OLDPWD=")
	})
	slices.Sort(lines)
	return lines
}

func TestHookLeave(t *testing.T) {
	hookShells(t, func(t *testing.T, h *hooked) {
		out := h.c(h.out, "env; echo SPLIT; cd '"+h.a+"'; cd '"+h.out+"'; env; true")
		before, after, _ := strings.Cut(out, "SPLIT\n")
		if b, a := envLines(strings.TrimSpace(before)), envLines(strings.TrimSpace(after)); !slices.Equal(a, b) {
			t.Errorf("before\n%s\nafter\n%s", b, a)
		}
		h.has(after, "GH_TOKEN=main'\n$(x)", "EMPTY_TOKEN=\n")

		// What the user changes inside survives, except logins, paths into the container and homies' own variables.
		set := func(k, v string) string {
			if h.sh == "fish" {
				return "set -gx " + k + " " + v + ";"
			}
			return "export " + k + "=" + v + ";"
		}
		out = h.c(h.out, "cd '"+h.a+"';"+set("FOO", "1")+set("PLAIN", "2")+set("PATH", "\"/extra:$PATH\"")+set("GH_TOKEN", "client")+
			set("NPM_TOKEN", "client")+set("XDG_CONFIG_HOME", "$HOME/.config")+set("GIT_SSH_COMMAND", "x")+
			"cd sub; echo in=$NPM_TOKEN; cd '"+h.out+"'; env")
		h.has(out, "in=client", "FOO=1\n", "PLAIN=2\n", "PATH=/extra:"+hookPath, "GH_TOKEN=main'")
		h.hasNot(out, "NPM_TOKEN", "XDG_CONFIG_HOME", "GIT_SSH_COMMAND", "GH_TOKEN=client")

		out = h.interactive(h.a, "echo x", "cd '"+h.out+"'", "echo LEF''T; exit")
		_, after, _ = strings.Cut(out, "LEFT")
		h.has(out, "[a]")
		h.hasNot(after, "[a]")
	})
}

func TestHookSwitch(t *testing.T) {
	hookShells(t, func(t *testing.T, h *hooked) {
		out := h.c(h.out, "cd '"+h.a+"' && cd '"+h.b+"' && env && echo SPLIT && cd '"+h.out+"' && env")
		inB, after, _ := strings.Cut(out, "SPLIT\n")
		h.has(inB, "HOME="+HomeDir("b")+"\n", "HOMIES_CONTAINER=b\n")
		h.hasNot(inB, HomeDir("a"), "GH_TOKEN")
		h.has(after, "HOME="+h.real+"\n", "GH_TOKEN=main'")
	})
}

func TestHookStartInside(t *testing.T) {
	hookShells(t, func(t *testing.T, h *hooked) {
		h.has(h.interactive(h.a+"/sub", "echo \"@$HOME@$GH_TOKEN@\""), "@"+HomeDir("a")+"@@", "[a]")

		// Startup files that run after the hook must not bring logins back.
		extra := "export GH_TOKEN=fromrc RC_TOKEN=fromrc MARK=yes PATH=\"/usr/bin:/bin:$PATH\"\nsawhome=$HOME\n"
		if h.sh == "fish" {
			extra = "set -gx GH_TOKEN fromrc; set -gx RC_TOKEN fromrc; set -gx MARK yes; set -gx PATH /usr/bin /bin $PATH; set -g sawhome $HOME\n"
		}
		h.rc(extra)
		for _, flag := range []string{"-c", "-lc", "-ic", "-lic"} {
			if h.sh == "fish" && flag == "-lic" {
				flag = "-ilc"
			}
			out := h.in(h.a, h.env, "", h.path, flag, "env; echo saw=$sawhome")
			h.has(out, "HOME="+HomeDir("a")+"\n", "MARK=yes", "PATH="+binDir(HomeDir("a"))+":", "saw="+h.real)
			h.hasNot(out, "_TOKEN")
			if h.sh != "fish" {
				// A first command that starts in a child shell.
				h.hasNot(h.in(h.a, h.env, "", h.path, flag, "(env); { env; } | cat"), "_TOKEN")
			}
			out = h.in(h.a, h.env, "", h.path, flag, "cd '"+h.out+"'; env")
			h.has(out, "GH_TOKEN=fromrc", "RC_TOKEN=fromrc", "HOME="+h.real+"\n")
		}
		out := h.interactive(h.a, "env | sort", "cd '"+h.out+"'; echo c=$RC_TOKEN=")
		h.has(out, "HOME="+HomeDir("a"), "c=fromrc=")
		h.hasNot(out, "_TOKEN=fromrc")
	})
}

func TestHookPlainCd(t *testing.T) {
	hookShells(t, func(t *testing.T, h *hooked) {
		const show = "; echo \"<$HOMIES_CONTAINER@$PWD@$HOME>\""
		main := func(dir string) string { return "<@" + dir + "@" + h.real + ">" }
		in := func(name, dir string) string { return "<" + name + "@" + dir + "@" + HomeDir(name) + ">" }
		for _, cd := range []string{"cd", "cd ~", "cd \"$HOME\"", "cd ~; cd ~"} {
			h.has(h.c(h.out, "cd '"+h.a+"'; "+cd+show), main(h.real))
		}
		h.has(h.c(h.a, "cd ~"+show), main(h.real)) // a terminal that opened in the folder
		// Folders reached through ~ are the real ones, so going up does not end in a container.
		h.has(h.c(h.a, "cd ~/w/a/sub"+show+"; cd ~/w/b"+show+"; cd ~/out"+show+"; cd .."+show),
			in("a", h.a+"/sub"), in("b", h.b), main(h.out), main(h.real))
		// Hidden folders are the container's own.
		h.has(h.c(h.a, "cd ~/.homies"+show), in("a", HomeDir("a")+"/.homies"))
		out := h.interactive(h.a, "cd ~", "echo 1"+show, "cd -", "echo 2"+show)
		h.has(out, main(h.real), in("a", h.a))
		if out, err := run(t, append(slices.Clone(h.env), "PWD="+h.a), "", "/bin/sh", "-c", "cd '"+h.a+"' && exec '"+h.path+"' -c 'cd ~; echo $GH_TOKEN'"); err != nil || !strings.Contains(out, "main") {
			t.Errorf("the main login is not back: %v %s", err, out)
		}
	})
}

func TestEnterWarnsInOtherFolder(t *testing.T) {
	hookShells(t, func(t *testing.T, h *hooked) {
		out := h.interactive(h.out, "env SHELL='"+h.path+"' '"+homiesBin+"' enter a", "cd '"+h.a+"'", "echo O''NE", "cd '"+h.b+"/'", "echo TW''O", "exit")
		const warning = "opens b, but this shell stays in a"
		before, after, _ := strings.Cut(out, "ONE")
		h.hasNot(before, warning)
		if n := strings.Count(after, warning); n != 1 {
			t.Errorf("%d warnings in %s", n, after)
		}
	})
}

func TestHookNonInteractive(t *testing.T) {
	hookShells(t, func(t *testing.T, h *hooked) {
		h.has(h.c(h.a, "env"), "HOME="+HomeDir("a")+"\n")
		write(t, join(h.real, "script"), "env\n")
		h.has(h.in(h.a, h.env, "", h.path, join(h.real, "script")), "HOME="+HomeDir("a")+"\n")
		h.has(h.in(h.a, h.env, "env\n", h.path), "HOME="+HomeDir("a")+"\n")
		write(t, join(h.a, "local"), "env\n")
		h.has(h.in(h.a, h.env, "", h.path, "./local"), "HOME="+HomeDir("a")+"\n")
		if h.sh == "bash" { // it also looks for a script in PATH, and $0 is then not the full path
			env := append(slices.Clone(h.env), "PATH="+h.real+":"+hookPath)
			h.has(h.in(h.a, env, "", h.path, "script"), "HOME="+HomeDir("a")+"\n")
		}
		if h.sh != "fish" {
			out := h.c(h.out, "f() { cd '"+h.a+"'; env; }; (cd '"+h.b+"' && env); (f); echo c=$HOME=")
			h.has(out, "HOME="+HomeDir("a")+"\n", "HOME="+HomeDir("b")+"\n", "c="+h.real+"=")
			h.hasNot(out, "GH_TOKEN")
		}
	})
}

func TestHookManualEnterWins(t *testing.T) {
	hookShells(t, func(t *testing.T, h *hooked) {
		script := "cd '" + h.b + "' && echo \"@$HOMIES_CONTAINER@$HOME@$GH_TOKEN@\""
		want := "@a@" + HomeDir("a") + "@@"
		h.has(h.in(h.out, h.env, "", homiesBin, "run", "a", h.path, "-c", script), want)
		h.has(h.in(h.out, h.env, script+"\nexit\n", homiesBin, "enter", "a"), want)
		h.has(h.in(h.a, h.env, "", h.path, "-c", h.sh+" -c "+quoteSh(script)), want)
	})
}

// blocked checks an environment that may reach no login at all.
func (h *hooked) blocked(out string) {
	h.t.Helper()
	h.has(out, "homies: ", "HOME="+failedHome()+"\n", "PLAIN=1")
	h.hasNot(out, "GH_TOKEN", "CODEX_HOME", "\nHOME="+h.real+"\n")
	if left, err := os.ReadDir(failedHome()); err != nil || len(left) > 0 {
		h.t.Errorf("the replacement home is not empty: %v %v", left, err)
	}
}

func TestHookBroken(t *testing.T) {
	hookShells(t, func(t *testing.T, h *hooked) {
		// PLAIN is unknown to a shell without homies, which hides everything it does not know.
		env, ssh := "env; echo PLAIN=1; ", "ssh -V; echo ssh=$status"
		if h.sh != "fish" {
			ssh = "ssh -V; echo ssh=$?"
		}
		check := func(name, out string) {
			t.Helper()
			h.blocked(out)
			if strings.Contains(out, "ssh=0") || !strings.Contains(out, "ssh=") {
				t.Errorf("%s: ssh still works:\n%s", name, out)
			}
		}
		config := read(t, configPath())
		write(t, configPath(), "{")
		check("config", h.c(h.out, "cd '"+h.a+"'; "+env+ssh))
		check("config at start", h.c(h.a, env+ssh))
		h.has(h.interactive(h.a, "echo x"), "[homies error]", configPath())
		// Repaired in the same shell.
		write(t, join(h.real, "good"), config)
		out := h.c(h.out, "cd '"+h.a+"'; cp '"+join(h.real, "good")+"' '"+configPath()+"'; echo SPLIT; cd sub; env; cd '"+h.out+"'; env")
		_, out, _ = strings.Cut(out, "SPLIT\n")
		h.has(out, "HOMIES_CONTAINER=a\n", "HOME="+h.real+"\n", "GH_TOKEN=main'")

		// The vault does not open: only that folder is blocked.
		vault := join(HomeDir("a"), vaultPaths()[0])
		if err := RemoveHome(vault); err != nil {
			t.Fatal(err)
		}
		mkdir(t, filepath.Dir(vault))
		if err := os.Symlink(h.out, vault); err != nil {
			t.Fatal(err)
		}
		check("vault", h.c(h.out, "cd '"+h.a+"'; "+env+ssh))
		h.has(h.c(h.out, "cd '"+h.a+"'; cd '"+h.out+"'; env"), "\nHOME="+h.real+"\n", "GH_TOKEN=main'")
		if err := os.Remove(vault); err != nil {
			t.Fatal(err)
		}

		// homies disappears while a shell is open.
		bin, old := join(h.real, "bin/homies"), homiesBin
		mkdir(t, filepath.Dir(bin))
		mustRun(t, h.env, "cp", homiesBin, bin)
		homiesBin = bin
		defer func() { homiesBin = old }()
		h.rc("")
		gone, back := "mv '"+bin+"' '"+bin+".x'; ", "mv '"+bin+".x' '"+bin+"'; "
		for _, dir := range []string{h.out, h.b} {
			out = h.c(dir, gone+"cd '"+h.a+"'; "+env+ssh+"; "+back+"echo SPLIT; cd sub; env; cd '"+h.out+"'; env")
			blocked, repaired, _ := strings.Cut(out, "SPLIT\n")
			check("missing", blocked)
			h.has(blocked, "open a new terminal")
			h.has(repaired, "HOME="+HomeDir("a")+"\n", "HOME="+h.real+"\n", "GH_TOKEN=main'")
		}
		// Without homies and without its settings nothing can be bound, so the terminal stays normal.
		out = h.c(h.out, gone+"mv '"+configPath()+"' '"+configPath()+".x'; cd '"+h.a+"'; env")
		h.has(out, "\nHOME="+h.real+"\n", "GH_TOKEN=main'")
	})
}

func TestHookSecretsStayInShell(t *testing.T) {
	hookShells(t, func(t *testing.T, h *hooked) {
		script := "cd '" + h.a + "'; env"
		secret := []string{"main'", "_homies_state=", "HOMIES_HOOK_STATE={", base64.StdEncoding.EncodeToString([]byte("main'"))[:6]}
		h.hasNot(h.c(h.out, script), secret...)
		if h.sh == "fish" {
			return
		}
		h.hasNot(h.c(h.out, script+" >/dev/null; set -x; cd '"+h.out+"'; cd '"+h.a+"'; set +x"), secret...)
		// With allexport from the start, a child must not get the values, nor switch by itself.
		out := h.in(h.out, h.env, "", h.path, "-a", "-c", script+"; "+h.sh+" -c \"cd '"+h.b+"'; env\"")
		h.hasNot(out, append(secret, "HOMIES_CONTAINER=b")...)
	})
}

func TestHookOddShells(t *testing.T) {
	hookShells(t, func(t *testing.T, h *hooked) {
		odd := join(h.real, "w/it's $(touch pwned) \"x\"\n*")
		mkdir(t, odd)
		mustRun(t, os.Environ(), homiesBin, "bind", "a", odd)
		if h.sh == "fish" {
			h.has(h.c(h.out, "set dir "+quoteFish(odd)+"; cd $dir; and echo c=$HOMIES_CONTAINER="), "c=a=")
			// A universal variable must be hidden and must not be deleted.
			env := slices.DeleteFunc(slices.Clone(h.env), func(kv string) bool {
				return strings.HasPrefix(kv, "GH_TOKEN=") || strings.HasPrefix(kv, "CODEX_HOME=")
			})
			out := h.in(h.out, env, "", h.path, "-c", "set -Ux GH_TOKEN universal; set -Ux CODEX_HOME ~/.codex; cd '"+h.a+"'; env; echo SPLIT; cd '"+h.out+"'; env")
			in, after, _ := strings.Cut(out, "SPLIT\n")
			h.hasNot(in, "GH_TOKEN=u", "CODEX_HOME=/")
			h.has(after, "GH_TOKEN=universal", "CODEX_HOME="+h.real)
			return
		}
		opts := map[string]string{"zsh": "setopt ERR_EXIT NO_UNSET SH_WORD_SPLIT KSH_ARRAYS GLOB_SUBST; IFS=/a", "bash": "set -euo pipefail; IFS=/a"}[h.sh]
		show := "echo \"c=$HOMIES_CONTAINER=\"; "
		out := h.c(h.out, opts+"; cd "+quoteSh(odd)+"; "+show+"cd '"+h.b+"' && "+show+"cd '"+h.out+"'; echo \"c=$HOME=\"; [[ -o errexit ]] && echo still-e")
		h.has(out, "c=a=", "c=b=", "c="+h.real+"=", "still-e")
		if exists(join(h.out, "pwned")) {
			t.Error("a folder name was executed")
		}
	})
}

// The hook keeps what the user already has: cd functions, prompt hooks and traps.
func TestHookKeepsUserHooks(t *testing.T) {
	hookShells(t, func(t *testing.T, h *hooked) {
		switch h.sh {
		case "zsh":
			h.rc("chpwd_functions=(mychpwd); precmd_functions=(myprecmd)\nmychpwd() { echo CHPWD=$HOMIES_CONTAINER= }\nmyprecmd() { PS1='mine> '; echo PRECMD }\n")
		case "bash":
			h.rc("cd() { builtin cd \"$@\"; echo CHPWD=; }\nz() { builtin cd \"$@\"; }\nPROMPT_COMMAND=\"PS1='mine> '; echo PRECMD\"\n")
		case "fish":
			h.rc("function fish_prompt; echo \"mine$status> \"; end; function mychpwd --on-variable PWD; echo CHPWD; end\n")
		}
		out := h.interactive(h.out, "cd '"+h.a+"'", "echo c=$HOMIES_CONTAINER=", "cd '"+h.out+"' && echo \"c=$HOMIES_CONTAINER=main\"")
		h.has(out, "CHPWD", "mine", "[a]", "c=a=", "c==main")
		if h.sh != "fish" {
			h.has(out, "PRECMD")
		}
		if h.sh == "bash" {
			h.has(h.interactive(h.out, "z '"+h.a+"' && echo c=$HOMIES_CONTAINER=", "mkdir -p q; echo last=$_="), "c=a=", "last=q=")
			write(t, join(h.real, ".bashrc"), "trap 'echo MYTRAP' DEBUG\n"+read(t, join(h.real, ".bashrc")))
			h.has(h.interactive(h.a, "echo c=$HOMIES_CONTAINER="), "c=a=", "MYTRAP")
		}
	})
}

// A trap that the user sets after the hook replaces the one that opens the container.
func TestHookUserTrap(t *testing.T) {
	hookShells(t, func(t *testing.T, h *hooked) {
		if h.sh != "bash" {
			t.Skip("bash only")
		}
		for name, trap := range map[string]string{"plain": "trap 'echo MYTRAP' DEBUG", "more": "trap -- 'echo MYTRAP' USR1 DEBUG",
			"chained": "eval \"set -- $(trap -p DEBUG)\"; trap \"${3-}\"$'\\necho MYTRAP' DEBUG"} {
			h.rc(trap + "\nexport RC_TOKEN=fromrc\n")
			for _, flag := range []string{"-c", "-lc", "-ic"} {
				out := h.in(h.a, h.env, "", h.path, flag, "env; cd '"+h.b+"' && env; trap -p")
				h.has(out, "HOME="+HomeDir("a")+"\n", "HOME="+HomeDir("b")+"\n", "MYTRAP")
				h.hasNot(out, "_TOKEN=", "homies_after")
				if t.Failed() {
					t.Fatal(name, flag)
				}
			}
		}
	})
}

// The user's startup file is also read inside a container and by every "source ~/.zshrc".
func TestHookTwice(t *testing.T) {
	hookShells(t, func(t *testing.T, h *hooked) {
		load := map[string]string{"zsh": ". '" + join(h.real, ".zshenv") + "'", "bash": ". '" + join(h.real, ".bashrc") + "'", "fish": "source '" + join(h.real, ".config/fish/config.fish") + "'"}[h.sh]
		out := h.c(h.a, load+"; echo c=$HOMIES_CONTAINER=; cd '"+h.out+"'; "+load+"; env")
		h.has(out, "c=a=", "GH_TOKEN=main'", "\nHOME="+h.real+"\n")
		for _, flag := range []string{"-c", "-lc", "-ic"} {
			out = h.in(h.b, h.env, "", homiesBin, "run", "a", h.path, flag, "echo c=$HOMIES_CONTAINER=$HOME=; "+shExit(h.sh))
			h.has(out, "c=a="+HomeDir("a")+"=")
			h.hasNot(out, "cannot restore")
		}
	})
}

func shExit(sh string) string {
	if sh == "fish" {
		return "homies reapply fish >/dev/null; true"
	}
	return "true"
}

func TestHookScriptUnknown(t *testing.T) {
	sandbox(t)
	for sh, want := range map[string]string{"pwsh": "Windows", "csh": "unknown shell"} {
		if script, err := HookScript(sh); err == nil || script != "" || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %q %v", sh, script, err)
		}
	}
}

func TestHookFast(t *testing.T) {
	real := containers(t, "a")
	mkdir(t, join(real, "w"))
	env := append(os.Environ(), "HOME="+real, "HOMIES_HOOK_SHELL=zsh")
	var times []time.Duration
	for range 50 {
		start := time.Now()
		cmd := exec.Command(homiesBin, "hook-env", join(real, "w"))
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil || len(out) > 0 {
			t.Fatalf("%v %s", err, out)
		}
		times = append(times, time.Since(start))
	}
	slices.Sort(times)
	t.Logf("median %v", times[25])
	if times[25] > 20*time.Millisecond {
		t.Errorf("median %v", times[25])
	}
}
