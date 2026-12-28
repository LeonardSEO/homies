package homies

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

var (
	homiesBin, _ = os.Executable()

	secretNames = []string{"TOKEN", "SECRET", "PASSWORD", "PASSWD", "PASSPHRASE", "JWT", "BEARER", "COOKIE", "AUTHORIZATION", "CREDENTIAL", "API_KEY", "APIKEY", "ACCESS_KEY", "PRIVATE_KEY"}
	secretParts = regexp.MustCompile(`(^|_)(PAT|AUTH|PASS)(_|$)|(^|_)KEY$|_PWD$|^(BW|OP)_SESSION|^(GIT_)?ASKPASS$|^GIT_CONFIG_(GLOBAL|SYSTEM|COUNT|PARAMETERS|KEY_|VALUE_)`)
	xdgHome     = regexp.MustCompile(`^XDG_(CONFIG|DATA|STATE|CACHE)_HOME$`)
	configName  = regexp.MustCompile(`CONFIG|NETRC|_CONF(_|$)|RC$`)
	loginInURL  = regexp.MustCompile(`://[^/\s:@]*:[^/\s@]+@`)
	javaHome    = regexp.MustCompile(`\s*"-Duser\.home=[^"]*"`) // as written by homies
	foldCase    = runtime.GOOS == "darwin" || runtime.GOOS == "windows"
)

// under returns path relative to base when it is base itself or lies inside it.
func under(base, path string) (string, bool) {
	base, path = filepath.Clean(base), filepath.Clean(path)
	if len(path) < len(base) || !samePath(path[:len(base)], base) {
		return "", false
	}
	rest := path[len(base):]
	if rest == "" {
		return ".", true
	}
	return rest[1:], os.IsPathSeparator(rest[0])
}

func samePath(a, b string) bool {
	if foldCase {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func hasSecretName(name string) bool {
	return secretParts.MatchString(name) || slices.ContainsFunc(secretNames, func(s string) bool { return strings.Contains(name, s) })
}

func lookupEnv(env []string, name string) (string, bool) {
	for _, kv := range env {
		if k, v, _ := strings.Cut(kv, "="); k == name {
			return v, true
		}
	}
	return "", false
}

func runtimeDir(home string) string { return filepath.Join(home, ".homies", "run") }

func busSocket(home string) string { return filepath.Join(runtimeDir(home), "bus") }

// busAddress escapes the socket path the way D-Bus wants it.
func busAddress(home string) string {
	var b strings.Builder
	for _, c := range []byte(busSocket(home)) {
		if c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || strings.IndexByte("-_/.", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02x", c)
		}
	}
	return "unix:path=" + b.String()
}

// ContainerEnv turns base into the environment of a container. It returns the names it left out.
func ContainerEnv(base []string, realHome, name string, c *Container) (env, dropped []string) {
	home, bin, sep := HomeDir(name), binDir(HomeDir(name)), string(os.PathListSeparator)
	set := [][2]string{
		{"HOME", home}, {"HOMIES_CONTAINER", name}, {"HOMIES_REAL_HOME", realHome}, {"HOMIES_ROOT", Root()}, {"HOMIES_BIN", homiesBin},
		// Wins over core.sshCommand, which may name a key of the main terminal.
		{"GIT_SSH_COMMAND", "ssh -F " + quoteSh(filepath.ToSlash(sshConfig(home)))},
		// npm keeps its global settings, which can hold a token, inside the shared installs.
		{"npm_config_globalconfig", filepath.Join(home, ".homies", "npmrc")},
	}
	if runtime.GOOS == "darwin" {
		set = append(set, [2]string{"CFFIXED_USER_HOME", home}) // Apple's libraries ignore HOME
	}
	if c.Browser == "firefox" {
		// Only the name: gh and others split this value at spaces, and Vite expects exactly "open".
		set = append(set, [2]string{"BROWSER", browserTool()})
	}
	_, nested := lookupEnv(base, "HOMIES_CONTAINER")
	if runtime.GOOS == "linux" {
		// The user's own bus and runtime folder lead to the keyring and Podman logins of the main terminal.
		set = append(set, [2]string{"DBUS_SESSION_BUS_ADDRESS", busAddress(home)}, [2]string{"XDG_RUNTIME_DIR", runtimeDir(home)})
	}
	if runtime.GOOS == "windows" {
		local := filepath.Join(home, "AppData", "Local")
		drive := filepath.VolumeName(home)
		set = append(set, [2]string{"USERPROFILE", home}, [2]string{"APPDATA", filepath.Join(home, "AppData", "Roaming")},
			[2]string{"LOCALAPPDATA", local}, [2]string{"TEMP", filepath.Join(local, "Temp")}, [2]string{"TMP", filepath.Join(local, "Temp")},
			[2]string{"HOMEDRIVE", drive}, [2]string{"HOMEPATH", home[len(drive):]},
			// Git Credential Manager asks Windows for the profile and ignores USERPROFILE.
			[2]string{"GCM_CREDENTIAL_STORE", "dpapi"}, [2]string{"GCM_DPAPI_STORE_PATH", filepath.Join(home, ".gcm", "dpapi_store")})
	}
	java, _ := lookupEnv(base, "JAVA_TOOL_OPTIONS")
	set = append(set, [2]string{"JAVA_TOOL_OPTIONS", strings.TrimSpace(javaHome.ReplaceAllString(java, "") + ` "-Duser.home=` + home + `"`)})
	oldRuntime, _ := lookupEnv(base, "XDG_RUNTIME_DIR")
	path := bin
	pathName := "PATH"
	for _, kv := range base {
		k, v, _ := strings.Cut(kv, "=")
		upper := k
		if runtime.GOOS == "windows" {
			upper = strings.ToUpper(k)
		}
		switch {
		case slices.ContainsFunc(set, func(s [2]string) bool { return strings.EqualFold(s[0], k) }):
			continue
		case upper == "WAYLAND_DISPLAY" && runtime.GOOS == "linux" && !filepath.IsAbs(v):
			env = append(env, k+"="+filepath.Join(oldRuntime, v)) // it is relative to XDG_RUNTIME_DIR, which changes
			continue
		case upper == "PATH":
			pathName = k
			for _, p := range filepath.SplitList(v) {
				if _, ours := under(Root(), p); !ours {
					path += sep + p
				}
			}
			continue
		case upper == "BROWSER" && nested && v == browserTool(): // left over from another choice
			dropped = append(dropped, k)
			continue
		case k == "" || upper == "PWD" || upper == "OLDPWD" || slices.Contains(c.Keep, k):
			env = append(env, kv)
			continue
		case upper == "ZDOTDIR" || upper == "BASH_ENV" || upper == "GNOME_KEYRING_CONTROL": // would load the real startup files without restoring the container
			dropped = append(dropped, k)
			continue
		case hasSecretName(strings.ToUpper(k)) || ((loginInURL.MatchString(v) || urlUser.MatchString(v)) && !strings.HasSuffix(strings.ToUpper(k), "_PROXY")):
			dropped = append(dropped, k)
			continue
		}
		if _, own := under(home, v); xdgHome.MatchString(k) && !own { // every container would find the same logins there
			dropped = append(dropped, k)
			continue
		}
		// Settings can hold a login, also in a visible folder such as ~/dotfiles.
		if up := strings.ToUpper(k); configName.MatchString(up) && !strings.HasPrefix(up, "PKG_CONFIG") &&
			len(homePaths(realHome, strings.ReplaceAll(v, home, ""))) > 0 {
			dropped = append(dropped, k)
			continue
		}
		private := func(p string) bool { return leadsToMain(p, realHome, home, c) }
		if private(v) {
			parts := filepath.SplitList(v)
			isList := !slices.ContainsFunc(parts, func(p string) bool { return p != "" && !filepath.IsAbs(p) })
			left := slices.DeleteFunc(parts, private)
			if !isList || len(left) == 0 {
				dropped = append(dropped, k)
				continue
			}
			kv = k + "=" + strings.Join(left, sep)
		}
		env = append(env, kv)
	}
	for _, s := range set {
		env = append(env, s[0]+"="+s[1])
	}
	slices.Sort(dropped)
	return append(env, pathName+"="+path), dropped
}
