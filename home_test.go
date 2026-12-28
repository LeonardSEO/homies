package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func join(base, rel string) string { return filepath.Join(base, filepath.FromSlash(rel)) }

func TestBuildHomeSharesVisible(t *testing.T) {
	real := sandbox(t)
	write(t, join(real, "Developer/p/f"), "1")
	home := build(t, real, &Container{})
	write(t, join(home, "Developer/p/new"), "2")
	if read(t, join(home, "Developer/p/f")) != "1" || read(t, join(real, "Developer/p/new")) != "2" {
		t.Fatal("Developer is not shared")
	}
}

func TestInstallsShared(t *testing.T) {
	real := sandbox(t)
	paths := installPaths(runtime.GOOS)
	for _, p := range paths[1:] {
		write(t, join(real, p+"/file"), p)
	}
	home := build(t, real, &Container{})
	if exists(join(home, paths[0])) {
		t.Fatalf("%s should be missing", paths[0])
	}
	write(t, join(real, paths[0]+"/file"), paths[0])
	home = build(t, real, &Container{})
	for _, p := range paths {
		if got := read(t, join(home, p+"/file")); got != p {
			t.Errorf("%s: got %q", p, got)
		}
	}
}

func TestInstallBothWays(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		if py, err = exec.LookPath("python"); err != nil {
			t.Skip("no python")
		}
	}
	real := sandbox(t)
	base := []string{"PATH=" + os.Getenv("PATH"), "SYSTEMROOT=" + os.Getenv("SYSTEMROOT")}
	mainEnv := append([]string{"HOME=" + real, "USERPROFILE=" + real, "APPDATA=" + join(real, "AppData/Roaming")}, base...)
	const site = "import site;print(site.getusersitepackages())"
	write(t, filepath.Join(mustRun(t, mainEnv, py, "-c", site), "frommain.py"), "print('main ok')")
	c := &Container{}
	home := build(t, real, c)
	env, _ := ContainerEnv(base, real, "a", c)
	if out := mustRun(t, env, py, "-c", "import frommain"); out != "main ok" {
		t.Fatal(out)
	}
	boxSite := mustRun(t, env, py, "-c", site)
	if !strings.HasPrefix(boxSite, home) {
		t.Fatalf("python does not use the container home: %s", boxSite)
	}
	write(t, filepath.Join(boxSite, "frombox.py"), "print('box ok')")
	if out := mustRun(t, mainEnv, py, "-c", "import frombox"); out != "box ok" {
		t.Fatal(out)
	}
}

// Files where tools are known to keep logins. None may be reachable from a container.
var loginFiles = []string{
	".ssh/id_ed25519", ".aws/credentials", ".config/gh/hosts.yml", ".config/gcloud/credentials.db", ".docker/config.json",
	".cargo/credentials.toml", ".m2/settings.xml", ".gradle/gradle.properties", ".composer/auth.json", ".gem/credentials",
	".local/share/gem/credentials", ".cache/huggingface/token", ".local/share/uv/credentials/credentials.toml",
	".local/share/com.vercel.cli/auth.json", ".local/share/opencode/auth.json", ".deno/credentials.json", ".supabase/access-token",
	".git-credentials", ".netrc", ".pypirc", ".kube/config", ".codex/auth.json", ".claude/.credentials.json", ".newtool/session",
	".gnupg/secring.gpg", "Library/Keychains/login.keychain-db", "Library/Application Support/com.vercel.cli/auth.json",
	"Library/Preferences/.wrangler/config/default.toml", "AppData/Roaming/GitHub CLI/hosts.yml",
	"AppData/Roaming/uv/credentials/credentials.toml", "AppData/Roaming/com.vercel.cli/Data/auth.json",
}

func TestLoginsStayOut(t *testing.T) {
	real := sandbox(t)
	for _, f := range loginFiles {
		write(t, join(real, f), "secret")
	}
	for _, p := range installPaths(runtime.GOOS) {
		mkdir(t, join(real, p))
	}
	home := build(t, real, &Container{})
	for _, f := range loginFiles {
		if exists(join(home, f)) {
			t.Errorf("%s is reachable from the container", f)
		}
	}
}

func TestNpmrcFiltered(t *testing.T) {
	real := sandbox(t)
	write(t, join(real, ".npmrc"), "//registry.npmjs.org/:_authToken=npm_x\n_password=y\nemail=me@x.test\n")
	home := build(t, real, &Container{})
	if exists(join(home, ".npmrc")) {
		t.Fatal("a file with only logins should not be created")
	}
	write(t, join(real, ".npmrc"), "prefix=~/.npm-global\n@acme:registry = https://npm.acme.test/\nregistry=https://u:pw@x.test/\n//x.test/:_authToken=npm_x\ncache=${NPM_SECRET}/c\n")
	home = build(t, real, &Container{})
	got := read(t, join(home, ".npmrc"))
	if !strings.Contains(got, "prefix="+real) || !strings.Contains(got, "@acme:registry=https://npm.acme.test/") {
		t.Errorf("settings missing: %s", got)
	}
	for _, bad := range []string{"npm_x", "pw", "NPM_SECRET"} {
		if strings.Contains(got, bad) {
			t.Errorf("leaked %s: %s", bad, got)
		}
	}
	write(t, join(home, ".npmrc"), "//registry.npmjs.org/:_authToken=client")
	build(t, real, &Container{})
	if !strings.Contains(read(t, join(home, ".npmrc")), "client") {
		t.Fatal("rebuild erased the container login")
	}
}

func TestGitConfigIncludes(t *testing.T) {
	real := sandbox(t)
	original := "[user]\n\tname = Main\n[core]\n\texcludesfile = ~/.gitignore_global\n"
	write(t, join(real, ".gitconfig"), original)
	write(t, join(real, ".gitignore_global"), "*.log")
	c := &Container{}
	home := build(t, real, c)
	env, _ := ContainerEnv(os.Environ(), real, "a", c)
	if got := mustRun(t, env, "git", "config", "--global", "--includes", "user.name"); got != "Main" {
		t.Fatalf("user.name = %q", got)
	}
	if read(t, join(home, ".gitignore_global")) != "*.log" {
		t.Fatal("global ignore file missing")
	}
	mustRun(t, env, "git", "config", "--global", "x.y", "z")
	build(t, real, c)
	if got := mustRun(t, env, "git", "config", "--global", "x.y"); got != "z" {
		t.Fatalf("x.y = %q", got)
	}
	if read(t, join(real, ".gitconfig")) != original {
		t.Fatal("the real .gitconfig changed")
	}
}

func TestShellFilesReapply(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix shells")
	}
	real := sandbox(t)
	rc := "export GH_TOKEN=leak CODEX_HOME=$HOME/.codex MARK=yes\nexport PATH=/usr/bin:$PATH:$HOME/.local/bin\n"
	for _, f := range []string{".zshenv", ".zprofile", ".zshrc", ".bashrc", ".bash_profile", ".profile"} {
		write(t, join(real, f), rc)
	}
	write(t, join(real, ".config/fish/config.fish"), "set -gx GH_TOKEN leak\nset -gx CODEX_HOME $HOME/.codex\nset -gx MARK yes\nset -gx PATH /usr/bin $PATH $HOME/.local/bin\n")
	c := &Container{}
	home := build(t, real, c)
	if err := (&Store{Containers: map[string]*Container{"a": c}}).Save(); err != nil {
		t.Fatal(err)
	}
	fake := join(home, ".homies/bin/ssh")
	write(t, fake, "#!/bin/sh\n")
	if err := os.Chmod(fake, 0o755); err != nil {
		t.Fatal(err)
	}
	env, _ := ContainerEnv([]string{"PATH=/usr/bin:/bin", "TERM=dumb"}, real, "a", c)
	const show = `echo "@$HOME|$GH_TOKEN|$CODEX_HOME|$MARK|$(command -v ssh)|$PATH@"`
	for _, args := range [][]string{{"zsh", "-c"}, {"zsh", "-lc"}, {"zsh", "-ic"}, {"zsh", "-lic"}, {"bash", "-lc"}, {"bash", "-ic"}, {"fish", "-c"}, {"fish", "-lc"}} {
		sh, err := exec.LookPath(args[0])
		if err != nil {
			t.Logf("%s not installed", args[0])
			continue
		}
		out := mustRun(t, env, sh, args[1], show)
		if want := "@" + home + "|||yes|" + fake + "|"; !strings.Contains(out, want) {
			t.Errorf("%v\n got %s\nwant %s", args, out, want)
		}
		if !strings.Contains(out, join(real, ".local/bin")) {
			t.Errorf("%v: PATH lost an entry from the real startup file: %s", args, out)
		}
	}
	broken := append(env, "HOMIES_BIN=/nonexistent")
	if out, err := run(t, broken, "", "bash", "-lc", "echo REACHED"); err == nil || strings.Contains(out, "REACHED") {
		t.Errorf("shell started without homies: %s", out)
	}
}

func TestShareRejectsEscape(t *testing.T) {
	real := sandbox(t)
	for _, bad := range []string{"../x", real, "/etc", "", ".", "Library", "Library/Keychains", ".homies"} {
		if err := BuildHome(real, HomeDir("a"), &Container{Shared: []string{bad}}); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

// Sharing a parent folder must never write homies files through the link.
func TestShareWholeParent(t *testing.T) {
	real := sandbox(t)
	write(t, join(real, ".config/fish/config.fish"), "# real\n")
	write(t, join(real, ".cargo/bin/x"), "x")
	write(t, join(real, ".cargo/config.toml"), "x")
	build(t, real, &Container{})
	home := build(t, real, &Container{Shared: []string{".cargo", ".config"}})
	if !exists(join(home, ".cargo/config.toml")) || read(t, join(real, ".config/fish/config.fish")) != "# real\n" {
		t.Fatal("sharing a parent failed or changed the real files")
	}
	write(t, join(home, ".own/login"), "client")
	write(t, join(real, ".own/login"), "main")
	if err := BuildHome(real, home, &Container{Shared: []string{".own"}}); err == nil || read(t, join(home, ".own/login")) != "client" {
		t.Fatal("container data was replaced")
	}
}

func TestRemoveHomeKeepsShared(t *testing.T) {
	real := sandbox(t)
	write(t, join(real, "Developer/p/f"), "1")
	write(t, join(real, ".cargo/bin/x"), "x")
	home := build(t, real, &Container{})
	write(t, join(home, ".tool/ro/login"), "x")
	if err := os.Chmod(join(home, ".tool/ro"), 0o500); err != nil {
		t.Fatal(err)
	}
	if err := RemoveHome(home); err != nil {
		t.Fatal(err)
	}
	if exists(home) || !exists(join(real, "Developer/p/f")) || !exists(join(real, ".cargo/bin/x")) {
		t.Fatal("removed too little or too much")
	}
}
