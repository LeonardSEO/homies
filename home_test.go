package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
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

// The real profile has links and folders a made-up one lacks, such as "Application Data" on Windows.
func TestRealProfile(t *testing.T) {
	if os.Getenv("CI") == "" {
		t.Skip("only on a throwaway machine")
	}
	real, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOMIES_ROOT", t.TempDir())
	home := build(t, real, &Container{})
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	copies, _ := filepath.Glob(filepath.Join(gitDir(home), "*"))
	for _, f := range copies {
		_, left, _ := strings.Cut(read(t, f), "# Left out: ")
		t.Logf("git config copied, left out: %q", left)
	}
	private := []string{"Library", "AppData", "AppData/Roaming", "AppData/Local", "snap", ".config", ".ssh"}
	for _, e := range entries {
		t.Log(e.Name())
		got, err := os.Stat(filepath.Join(home, e.Name()))
		if err != nil {
			continue
		}
		for _, p := range private {
			if want, err := os.Stat(join(real, p)); err == nil && os.SameFile(got, want) {
				t.Errorf("%s leads to the real %s", e.Name(), p)
			}
		}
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
	// The Playwright MCP server keeps a whole browser profile between the browsers.
	"Library/Caches/ms-playwright/mcp-chrome-1/Default/Cookies", ".cache/ms-playwright/mcp-chrome-1/Default/Cookies", "AppData/Local/ms-playwright/mcp-chrome-1/Default/Cookies",
	"AppData/Local/pnpm/config/rc", "AppData/Local/pnpm/config/auth.ini",
}

func TestLoginsStayOut(t *testing.T) {
	real := sandbox(t)
	for _, goos := range []string{"darwin", "linux", "windows"} {
		for _, p := range installPaths(goos) {
			for _, f := range loginFiles {
				if strings.HasPrefix(f, p+"/") {
					t.Errorf("%s shares %s", goos, f)
				}
			}
		}
	}
	for _, f := range loginFiles {
		write(t, join(real, f), "secret")
	}
	for _, p := range installPaths(runtime.GOOS) {
		mkdir(t, join(real, p))
	}
	if runtime.GOOS == "linux" {
		loginFiles = append(loginFiles, "snap/gh/current/.config/gh/hosts.yml")
		write(t, join(real, "snap/gh/current/.config/gh/hosts.yml"), "secret")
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

// npm also reads a settings file next to the packages it installed for everyone.
func TestNpmGlobalSettings(t *testing.T) {
	npm, err := exec.LookPath("npm")
	if err != nil {
		t.Skip("no npm")
	}
	real := sandbox(t)
	prefix := join(real, ".nvm/versions/node/v1")
	write(t, join(prefix, "etc/npmrc"), "init-author-name=main\n")
	base := []string{"PATH=" + os.Getenv("PATH"), "SYSTEMROOT=" + os.Getenv("SYSTEMROOT"), "npm_config_prefix=" + prefix}
	get := func(env []string) string { return mustRun(t, env, npm, "config", "get", "init-author-name") }
	if got := get(append(base, "HOME="+real, "USERPROFILE="+real)); got != "main" {
		t.Fatalf("npm does not read the file: %q", got)
	}
	home := build(t, real, &Container{})
	env, _ := ContainerEnv(base, real, "a", &Container{})
	if got := get(env); got == "main" {
		t.Error("the container reads the global settings of the main terminal")
	}
	write(t, join(home, ".npmrc"), "init-author-name=client\n")
	if got := get(env); got != "client" {
		t.Errorf("own settings: %q", got)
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

// A worktree whose repository moved away must not stop homies.
func TestGitConfigInBrokenRepo(t *testing.T) {
	real := sandbox(t)
	write(t, join(real, ".gitconfig"), "[user]\n\tname = Main\n")
	write(t, join(real, "broken/.git"), "gitdir: /nonexistent\n")
	t.Chdir(join(real, "broken"))
	build(t, real, &Container{})
}

func TestGitConfigFiltered(t *testing.T) {
	real := sandbox(t)
	slash := filepath.ToSlash(real)
	write(t, join(real, ".gitconfig"), `# leak0
[user]
	name = Main
	signingkey = `+slash+`/.ssh/leak1
[url "https://leak2@github.com/"]
	insteadOf = https://github.com/
[url "ssh://git@github.com/"]
	insteadOf = gh:
[http "https://x.test"]
	extraHeader = "Authorization: leak3"
[credential]
	helper = store --file `+slash+`/.leak4
	helper = cache
	helper = "!f() { echo password=leak5; }; f"
[github]
	token = leak6
[sendemail]
	smtpPass = leak7
[core]
	excludesFile = `+slash+`/.ignore
	askPass = /opt/leak10
[alias]
	say = "!echo \"a\\\\b\" ; true"
	flag
	pr = "!GH_TOKEN=leak11 gh pr"
	log1 = "!LESS=R git log"
[gitlab]
	private-pat = leak12
[include]
	path = .gitconfig.local
[includeIf "gitdir:~/Work/"]
	path = ~/.config/git/work
`)
	write(t, join(real, ".gitconfig.local"), "[gitlab]\n\ttoken = leak8\n[init]\n\tdefaultBranch = trunk\n")
	write(t, join(real, ".config/git/work"), "[user]\n\tname = Work\n[http]\n\textraheader = leak9\n")
	mkdir(t, join(real, "Work/repo"))
	c := &Container{}
	home := build(t, real, c)
	env, _ := ContainerEnv(os.Environ(), real, "a", c)
	mustRun(t, env, "git", "init", "-q", join(real, "Work/repo"))
	mainEnv := append(slices.Clone(env), "HOME="+real, "USERPROFILE="+real)
	for key, want := range map[string]string{
		"user.name": "Main", "init.defaultBranch": "trunk", "url.ssh://git@github.com/.insteadOf": "gh:",
		"credential.helper": "cache", "alias.log1": "!LESS=R git log", "core.excludesFile": slash + "/.ignore",
		"alias.say": mustRun(t, mainEnv, "git", "config", "--file", join(real, ".gitconfig"), "alias.say"),
	} {
		if got := mustRun(t, env, "git", "config", "--global", "--includes", "--get-all", key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	if got := mustRun(t, env, "git", "-C", join(real, "Work/repo"), "config", "user.name"); got != "Work" {
		t.Errorf("name in Work = %q", got)
	}
	filepath.WalkDir(home, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() && strings.Contains(read(t, p), "leak") {
			t.Errorf("login in %s:\n%s", p, read(t, p))
		}
		return nil
	})
	if exists(join(home, ".gitconfig.local")) {
		t.Error(".gitconfig.local is linked")
	}
	write(t, join(real, ".gitconfig"), "[user]\n\tname = Changed\n")
	build(t, real, c)
	if got := mustRun(t, env, "git", "config", "--global", "--includes", "user.name"); got != "Changed" {
		t.Errorf("change in the main terminal did not arrive: %q", got)
	}
}

// A home folder with a space must not hide a path from the filter.
func TestGitLoginPath(t *testing.T) {
	for value, want := range map[string]bool{
		`store --file "/Users/My Name/.git-credentials"`: true, `!cat </Users/My\ Name/.token`: true, `!x --f=/Users/My Name/Developer/../.token`: true,
		`/Users/My Name/Developer/x`: false, `/Users/My Name2/.token`: false, `/Users/My Name`: false,
	} {
		if got := hasGitLogin("credential.helper", value, "/Users/My Name", &Container{}); got != want {
			t.Errorf("%s: %v", value, got)
		}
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

// Whatever stops a startup file halfway, the shell that follows must be the container's or not start.
func TestShellFilesInterrupted(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix shells")
	}
	real := containers(t, "a")
	for what, rc := range map[string]string{
		"interrupt": "kill -INT $$; sleep 1", "fatal error": ": ${NOT_SET?stop}", "return": "return 1", "read-only token": "readonly GH_TOKEN", "read-only home": "readonly HOME",
	} {
		for _, f := range []string{".zshenv", ".zshrc", ".bashrc"} {
			write(t, join(real, f), "export GH_TOKEN=leak\n"+rc+"\n")
		}
		write(t, join(real, ".config/fish/config.fish"), "set -gx GH_TOKEN leak\n"+map[string]string{"interrupt": "kill -INT $fish_pid; sleep 1", "return": "return 1"}[what]+"\n")
		for _, sh := range []string{"zsh", "bash", "fish"} {
			if _, err := exec.LookPath(sh); err != nil {
				t.Logf("%s not installed", sh)
				continue
			}
			out, err := run(t, os.Environ(), "echo \"@$HOME|$GH_TOKEN@\"\n", homiesBin, "run", "a", sh, "-i")
			if !strings.Contains(out, "@"+HomeDir("a")+"|@") && exitOf(err) != exitRefused {
				t.Errorf("%s, %s: %v\n%s", sh, what, err, out)
			}
		}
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

// Another process can put a link in place of a folder while that folder is being removed.
func TestRemoveHomeRace(t *testing.T) {
	real := sandbox(t)
	work, box := join(real, "work"), join(real, "box")
	for i := range 500 {
		write(t, join(work, fmt.Sprint(i)), "x")
		write(t, join(box, fmt.Sprintf("work/%d", i)), "x")
	}
	done := make(chan error)
	go func() {
		for exists(join(box, "work/0")) {
		}
		done <- errors.Join(os.Rename(join(box, "work"), join(box, "moved")), makeLink(work, join(box, "work")))
	}()
	RemoveHome(box)
	if err := <-done; err != nil {
		t.Skip("not fast enough: ", err)
	}
	if left, _ := os.ReadDir(work); len(left) != 500 {
		t.Fatalf("%d files in the real home were deleted", 500-len(left))
	}
}
