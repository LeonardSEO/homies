package main

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func lookup(env []string, name string) (string, bool) {
	for _, kv := range env {
		if k, v, _ := strings.Cut(kv, "="); k == name {
			return v, true
		}
	}
	return "", false
}

func TestEnvHome(t *testing.T) {
	real := sandbox(t)
	env, _ := ContainerEnv([]string{"HOME=" + real, "PATH=/usr/bin"}, real, "a", &Container{})
	home := HomeDir("a")
	want := map[string]string{"HOME": home, "HOMIES_CONTAINER": "a", "HOMIES_REAL_HOME": real}
	if runtime.GOOS == "windows" {
		want["USERPROFILE"] = home
		want["APPDATA"] = join(home, "AppData/Roaming")
		want["LOCALAPPDATA"] = join(home, "AppData/Local")
	}
	for k, v := range want {
		if got, _ := lookup(env, k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	again, _ := ContainerEnv(env, real, "a", &Container{})
	slices.Sort(env)
	slices.Sort(again)
	if !slices.Equal(env, again) {
		t.Errorf("not stable:\n%v\n%v", env, again)
	}
}

func TestEnvDrops(t *testing.T) {
	real := sandbox(t)
	sep := string(os.PathListSeparator)
	in := map[string]string{
		"GH_TOKEN": "x", "NPM_TOKEN": "x", "AWS_SECRET_ACCESS_KEY": "x", "OPENAI_API_KEY": "x", "PGPASSWORD": "x", "SUPABASE_SERVICE_ROLE_KEY": "x", "GITHUB_PAT": "x", "OPENAI_KEY": "x", "REDIS_AUTH": "x", "DB_PASS": "x",
		"GIT_CONFIG_VALUE_0": "x", "GIT_CONFIG_COUNT": "1", "SSH_AUTH_SOCK": "/tmp/s",
		"DATABASE_URL": "postgres://u:pw@db.test/x", "KUBECONFIG": join(real, ".kube/config"), "XDG_CONFIG_HOME": join(real, ".config"),
		"CODEX_HOME": join(real, ".codex"),
	}
	keep := map[string]string{
		"JAVA_HOME": "/opt/java", "NVM_DIR": join(real, ".nvm"), "VIRTUAL_ENV": join(real, "Developer/p/.venv"), "LANG": "nl_NL.UTF-8",
		"HTTPS_PROXY": "http://u:pw@proxy.test", "HOMEPAGE": "https://x.test", "KEYTIMEOUT": "1", "SSH_ASKPASS": "/usr/bin/ask", "COMPAT": "1", "MY_TOKEN": "wanted",
	}
	env := []string{"PATH=" + join(real, ".foo/bin") + sep + "/usr/bin", "MIXED=" + join(real, ".secret") + sep + "/opt/ok"}
	for _, m := range []map[string]string{in, keep} {
		for k, v := range m {
			env = append(env, k+"="+v)
		}
	}
	out, dropped := ContainerEnv(env, real, "a", &Container{Keep: []string{"MY_TOKEN"}})
	for k := range in {
		if v, ok := lookup(out, k); ok {
			t.Errorf("%s survived: %s", k, v)
		}
		if !slices.Contains(dropped, k) {
			t.Errorf("%s not reported", k)
		}
	}
	for k, v := range keep {
		if got, _ := lookup(out, k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	if got, _ := lookup(out, "MIXED"); got != "/opt/ok" {
		t.Errorf("MIXED = %q", got)
	}
	path, _ := lookup(out, "PATH")
	if want := filepath.Join(HomeDir("a"), ".homies", "bin") + sep + join(real, ".foo/bin") + sep + "/usr/bin"; path != want {
		t.Errorf("PATH = %q, want %q", path, want)
	}
}
