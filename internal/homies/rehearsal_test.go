//go:build darwin

package homies

import (
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Fake logins. Every token is one repeated character, so any trace of it is easy to find.
var rehearsal = map[string]string{"main-user": strings.Repeat("0", 40), "client-a": strings.Repeat("a", 40), "client-b": strings.Repeat("b", 40)}

// The login and the check of each tool. X is the token, W the account, API the fake service.
var rehearsalTools = []struct{ tool, login, check, want string }{
	{"gh", `gh config set http_unix_socket $SOCK && echo gho_$X | gh auth login --with-token --hostname github.com --git-protocol ssh`, `gh api user --jq .login`, "$W"},
	{"gh", ``, `gh auth token`, "gho_$X"},
	{"supabase", `supabase login --token sbp_$X --profile $PROFILE`, `supabase orgs list --profile $PROFILE`, "$W"},
	{"vercel", `mkdir -p ~/Library/Application\ Support/com.vercel.cli && echo "{\"token\":\"$X\"}" >~/Library/Application\ Support/com.vercel.cli/auth.json`, `vercel whoami --api $API`, "$W"},
	{"wrangler", `mkdir -p ~/Library/Preferences/.wrangler/config && printf 'oauth_token = "%s"\nexpiration_time = "2099-01-01T00:00:00.000Z"\nscopes = ["account:read"]\n' $X >~/Library/Preferences/.wrangler/config/default.toml`, `CLOUDFLARE_API_BASE_URL=$API wrangler whoami`, "$W"},
	{"npm", `npm config set "//${API#http://}/:_authToken" npm_$X`, `npm whoami --registry $API`, "$W"},
	{"git", `printf 'protocol=https\nhost=git.test\nusername=%s\npassword=%s\n\n' $W $X | git -c credential.helper=osxkeychain credential approve`, `printf 'protocol=https\nhost=git.test\n\n' | git -c credential.helper=osxkeychain credential fill`, "password=$X"},
	{"uv", `uv auth login $API --token $X`, `uv auth token $API`, "$X"},
	{"pip3", `pip3 config --user set global.index-url https://$W:$X@pip.test/simple`, `pip3 config get global.index-url`, "$X"},
}

// TestRehearsal gives the main terminal and two containers their own fake login in the real CLIs.
// It needs those CLIs, so it only runs with HOMIES_REHEARSAL=1. The macOS sandbox blocks the internet.
func TestRehearsal(t *testing.T) {
	if os.Getenv("HOMIES_REHEARSAL") == "" {
		t.Skip("set HOMIES_REHEARSAL=1 on a Mac with the CLIs installed")
	}
	path := os.Getenv("PATH")
	real := containers(t, "client-a", "client-b")
	write(t, join(real, "work/project/file"), "shared")
	service := http.HandlerFunc(fakeService)
	web := httptest.NewServer(service)
	defer web.Close()
	sockDir, err := os.MkdirTemp("/tmp", "homies") // socket paths have a short limit
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(sockDir)
	sock, err := net.Listen("unix", filepath.Join(sockDir, "gh"))
	if err != nil {
		t.Fatal(err)
	}
	go http.Serve(sock, service)
	defer sock.Close()
	profile := join(real, "work/supabase.yaml")
	write(t, profile, fmt.Sprintf("name: fake\napi_url: %[1]s\ndashboard_url: %[1]s\nproject_host: x.test\n", web.URL))
	tmp := join(real, "../tmp")
	mkdir(t, tmp)

	// in runs a script as one of the three accounts and returns what it printed.
	in := func(who, script string) (string, error) {
		argv := []string{"-p", `(version 1)(allow default)(deny network-outbound (remote ip "*:*"))(allow network-outbound (remote ip "localhost:*"))`}
		if who != "main-user" {
			argv = append(argv, homiesBin, "run", who)
		}
		env := []string{"HOME=" + real, "HOMIES_REAL_HOME=" + real, "HOMIES_ROOT=" + Root(), "PATH=" + path, "TMPDIR=" + tmp, "USER=" + os.Getenv("USER"),
			"CI=1", "NO_COLOR=1", "WRANGLER_SEND_METRICS=false", "VERCEL_TELEMETRY_DISABLED=1",
			"API=" + web.URL, "PROFILE=" + profile, "SOCK=" + sock.Addr().String(), "W=" + who, "X=" + rehearsal[who]}
		return run(t, env, "", "sandbox-exec", append(argv, "sh", "-c", script)...)
	}
	if out, err := in("client-a", "curl -sS -m 5 https://1.1.1.1"); err == nil {
		t.Fatalf("the internet is not blocked: %s", out)
	}
	check := func(when string, accounts ...string) {
		t.Helper()
		var wg sync.WaitGroup
		for _, who := range accounts {
			for _, tool := range rehearsalTools {
				if _, err := exec.LookPath(tool.tool); err != nil {
					continue
				}
				wg.Go(func() {
					out, err := in(who, tool.check)
					want := strings.NewReplacer("$W", who, "$X", rehearsal[who]).Replace(tool.want)
					if err != nil || !strings.Contains(out, want) {
						t.Errorf("%s: %s in %s does not show %s: %v\n%s", when, tool.check, who, want, err, out)
					}
					for other := range rehearsal {
						if other != who && shows(out, other) {
							t.Errorf("%s: %s in %s shows %s\n%s", when, tool.check, who, other, out)
						}
					}
				})
			}
		}
		wg.Wait()
	}
	login := func(who string) {
		for _, tool := range rehearsalTools {
			if _, err := exec.LookPath(tool.tool); err != nil {
				t.Logf("%s is not installed", tool.tool)
			} else if out, err := in(who, tool.login); err != nil {
				t.Errorf("login of %s in %s: %v\n%s", tool.tool, who, err, out)
			}
		}
	}

	login("main-user")
	for _, tool := range rehearsalTools {
		if out, _ := in("client-a", tool.check); shows(out, "main-user") {
			t.Errorf("%s in a new container shows main: %s", tool.check, out)
		}
	}
	login("client-a")
	login("client-b")
	check("together", "main-user", "client-a", "client-b")
	env := os.Environ()
	mustRun(t, env, homiesBin, "stop", "client-a")
	mustRun(t, env, homiesBin, "stop", "client-b")
	check("after stop", "main-user", "client-a", "client-b")

	mustRun(t, env, homiesBin, "stop", "client-a")
	var wg sync.WaitGroup
	for i := range 20 {
		who := []string{"client-a", "client-b"}[i%2]
		wg.Go(func() {
			if out, err := in(who, "gh auth token"); err != nil || out != "gho_"+rehearsal[who] {
				t.Errorf("parallel start of %s: %v %s", who, err, out)
			}
		})
	}
	wg.Wait()

	// No account may have left its token in a file of another one, or in a shared folder.
	filepath.WalkDir(filepath.Dir(real), func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return nil
		}
		owner := "main-user"
		if rel, ok := under(Root(), p); ok {
			owner, _, _ = strings.Cut(filepath.ToSlash(rel), "/")
		}
		content, _ := os.ReadFile(p)
		for who, token := range rehearsal {
			if who != owner && strings.Contains(string(content), token) {
				t.Errorf("the token of %s is in %s", who, p)
			}
		}
		return nil
	})

	if out, err := run(t, env, "client-a\n", homiesBin, "rm", "client-a"); err != nil {
		t.Fatalf("rm: %v %s", err, out)
	}
	check("after rm", "main-user", "client-b")
	if exists(filepath.Dir(HomeDir("client-a"))) || read(t, join(real, "work/project/file")) != "shared" {
		t.Error("rm removed too little or too much")
	}
}

func shows(out, who string) bool {
	return strings.Contains(out, rehearsal[who]) || strings.Contains(out, who)
}

// fakeService answers every request of every CLI with the name of the account that asked.
func fakeService(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Oauth-Scopes", "repo, read:org, gist")
	for who, token := range rehearsal {
		if !strings.Contains(r.Header.Get("Authorization"), token) {
			continue
		}
		switch {
		case strings.HasPrefix(r.URL.Path, "/v1/"):
			fmt.Fprintf(w, `[{"id":%[1]q,"slug":%[1]q,"name":%[1]q}]`, who)
		case strings.HasPrefix(r.URL.Path, "/accounts"):
			fmt.Fprintf(w, `{"success":true,"errors":[],"messages":[],"result":[{"id":"1","name":%q}]}`, who)
		default:
			fmt.Fprintf(w, `{"success":true,"errors":[],"messages":[],"login":%[1]q,"username":%[1]q,"data":{"viewer":{"login":%[1]q}},
				"user":{"id":"1","uid":"1","username":%[1]q,"email":"x@x.test","name":%[1]q},"result":{"id":"1","email":%[2]q}}`, who, who+"@x.test")
		}
		return
	}
	http.Error(w, `{"message":"no login"}`, http.StatusUnauthorized)
}
