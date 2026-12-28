package homies

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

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
		if got, _ := lookupEnv(env, k); got != v {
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

func TestEnvOverridesAnyCase(t *testing.T) {
	real := sandbox(t)
	env, _ := ContainerEnv([]string{"NPM_CONFIG_GLOBALCONFIG=/etc/npmrc"}, real, "a", &Container{})
	if v, ok := lookupEnv(env, "NPM_CONFIG_GLOBALCONFIG"); ok {
		t.Errorf("npm may use %s", v)
	}
}

func TestEnvDrops(t *testing.T) {
	real := sandbox(t)
	sep := string(os.PathListSeparator)
	in := map[string]string{
		"GH_TOKEN": "x", "NPM_TOKEN": "x", "AWS_SECRET_ACCESS_KEY": "x", "OPENAI_API_KEY": "x", "PGPASSWORD": "x", "SUPABASE_SERVICE_ROLE_KEY": "x", "GITHUB_PAT": "x", "BW_SESSION": "x", "OP_SESSION_acme": "x", "OPENAI_KEY": "x", "REDIS_AUTH": "x", "DB_PASS": "x",
		"GIT_CONFIG_VALUE_0": "x", "GIT_CONFIG_COUNT": "1", "SSH_AUTH_SOCK": "/tmp/s",
		"DATABASE_URL": "postgres://u:pw@db.test/x", "KUBECONFIG": join(real, ".kube/config"), "XDG_CONFIG_HOME": join(real, ".config"),
		"CODEX_HOME": join(real, ".codex"),
		// An editor's askpass hands git the login of the editor.
		"GIT_ASKPASS": "/opt/editor/askpass.sh", "PIP_INDEX_URL": "https://token@pypi.test/simple", "UV_INDEX": "https://token:@pypi.test/simple",
		"MYSQL_PWD": "x", "KEY_PASSPHRASE": "x", "SESSION_JWT": "x", "API_BEARER": "x", "SITE_COOKIE": "x", "HTTP_AUTHORIZATION": "x",
		// These move settings to a shared folder, where every container finds the same logins.
		"GIT_CONFIG_GLOBAL": join(real, "dotfiles/gitconfig"), "XDG_DATA_HOME": join(real, "dotfiles/data"), "XDG_STATE_HOME": "/elsewhere/state",
	}
	keep := map[string]string{
		"JAVA_HOME": "/opt/java", "NVM_DIR": join(real, ".nvm"), "VIRTUAL_ENV": join(real, "Developer/p/.venv"), "LANG": "nl_NL.UTF-8",
		"HTTPS_PROXY": "http://u:pw@proxy.test", "HOMEPAGE": "https://x.test", "KEYTIMEOUT": "1", "SSH_ASKPASS": "/usr/bin/ask", "COMPAT": "1", "XDG_CACHE_HOME": join(HomeDir("a"), "cache"), "HTTP_PROXY": "http://me@proxy.test", "MY_TOKEN": "wanted",
	}
	fine := join(filepath.Dir(real), "ok")
	env := []string{"PATH=" + join(real, ".foo/bin") + sep + "/usr/bin", "MIXED=" + join(real, ".secret") + sep + fine}
	for _, m := range []map[string]string{in, keep} {
		for k, v := range m {
			env = append(env, k+"="+v)
		}
	}
	out, dropped := ContainerEnv(env, real, "a", &Container{Keep: []string{"MY_TOKEN"}})
	for k := range in {
		if v, ok := lookupEnv(out, k); ok {
			t.Errorf("%s survived: %s", k, v)
		}
		if !slices.Contains(dropped, k) {
			t.Errorf("%s not reported", k)
		}
	}
	for k, v := range keep {
		if got, _ := lookupEnv(out, k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	if got, _ := lookupEnv(out, "MIXED"); got != fine {
		t.Errorf("MIXED = %q", got)
	}
	path, _ := lookupEnv(out, "PATH")
	if want := filepath.Join(HomeDir("a"), ".homies", "bin") + sep + join(real, ".foo/bin") + sep + "/usr/bin"; path != want {
		t.Errorf("PATH = %q, want %q", path, want)
	}
}

// Values can point into the main home without being a plain path.
func TestEnvHomeInsideValue(t *testing.T) {
	real := sandbox(t)
	home, slash := HomeDir("a"), filepath.ToSlash(real)
	drop := map[string]string{
		"DOCKER_HOST": "unix://" + slash + "/.tool/docker.sock", "KRB5CCNAME": "FILE:" + slash + "/.krb5cc",
		"GRADLE_OPTS": "-Xmx1g -Dgradle.user.home=" + slash + "/.gradle", "MAVEN_ARGS": "-s '" + slash + "/.m2/settings.xml'",
		"CURL_HOME": real, "TOOL_HOME": real + "/", "AROUND": join(real, "Developer") + "/../.aws",
		"OTHER": "--home=" + filepath.ToSlash(HomeDir("b")),
	}
	keep := map[string]string{
		"PLAIN": "unix:///var/run/docker.sock", "SIBLING": real + "2/.aws", "OPTS": "--dir=" + slash + "/Developer --x=" + slash + "/.nvm",
		"OWN": "--home=" + home, "LATER": "~/.aws/config",
	}
	var env []string
	for _, m := range []map[string]string{drop, keep} {
		for k, v := range m {
			env = append(env, k+"="+v)
		}
	}
	out, dropped := ContainerEnv(env, real, "a", &Container{})
	for k := range drop {
		if v, ok := lookupEnv(out, k); ok || !slices.Contains(dropped, k) {
			t.Errorf("%s survived: %s", k, v)
		}
	}
	for k, v := range keep {
		if got, _ := lookupEnv(out, k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
}
