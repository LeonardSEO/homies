package main

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

var (
	homiesBin, _ = os.Executable()

	secretNames = []string{"TOKEN", "SECRET", "PASSWORD", "PASSWD", "CREDENTIAL", "API_KEY", "APIKEY", "ACCESS_KEY", "PRIVATE_KEY"}
	secretParts = regexp.MustCompile(`(^|_)(PAT|AUTH|PASS)(_|$)|(^|_)KEY$|^GIT_CONFIG_(COUNT|PARAMETERS|KEY_|VALUE_)`)
	loginInURL  = regexp.MustCompile(`://[^/\s:@]*:[^/\s@]+@`)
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

// ContainerEnv turns base into the environment of a container. It returns the names it left out.
func ContainerEnv(base []string, realHome, name string, c *Container) (env, dropped []string) {
	home, bin, sep := HomeDir(name), binDir(HomeDir(name)), string(os.PathListSeparator)
	set := [][2]string{
		{"HOME", home}, {"HOMIES_CONTAINER", name}, {"HOMIES_REAL_HOME", realHome}, {"HOMIES_ROOT", Root()}, {"HOMIES_BIN", homiesBin},
		// Wins over core.sshCommand, which may name a key of the main terminal.
		{"GIT_SSH_COMMAND", "ssh -F " + quoteSh(filepath.ToSlash(sshConfig(home)))},
	}
	if runtime.GOOS == "linux" {
		// The user's own bus leads to the keyring of the main terminal. Nothing listens here yet, so tools use files.
		set = append(set, [2]string{"DBUS_SESSION_BUS_ADDRESS", "unix:path=" + filepath.Join(home, ".homies", "bus")})
	}
	if runtime.GOOS == "windows" {
		local := filepath.Join(home, "AppData", "Local")
		drive := filepath.VolumeName(home)
		set = append(set, [2]string{"USERPROFILE", home}, [2]string{"APPDATA", filepath.Join(home, "AppData", "Roaming")},
			[2]string{"LOCALAPPDATA", local}, [2]string{"TEMP", filepath.Join(local, "Temp")}, [2]string{"TMP", filepath.Join(local, "Temp")},
			[2]string{"HOMEDRIVE", drive}, [2]string{"HOMEPATH", home[len(drive):]})
	}
	// private reports whether p belongs to the main terminal or to another container.
	private := func(p string) bool {
		if !filepath.IsAbs(p) {
			return false
		}
		if _, ok := under(home, p); ok {
			return false
		}
		if _, ok := under(Root(), p); ok {
			return true
		}
		rel, ok := under(realHome, p)
		return ok && rel != "." && !isShared(rel, runtime.GOOS, c)
	}
	path := bin
	pathName := "PATH"
	for _, kv := range base {
		k, v, _ := strings.Cut(kv, "=")
		upper := k
		if runtime.GOOS == "windows" {
			upper = strings.ToUpper(k)
		}
		switch {
		case slices.ContainsFunc(set, func(s [2]string) bool { return s[0] == upper }):
			continue
		case upper == "PATH":
			pathName = k
			for _, p := range filepath.SplitList(v) {
				if _, ours := under(Root(), p); !ours {
					path += sep + p
				}
			}
			continue
		case k == "" || upper == "PWD" || upper == "OLDPWD" || slices.Contains(c.Keep, k):
			env = append(env, kv)
			continue
		case upper == "ZDOTDIR" || upper == "BASH_ENV": // would load the real startup files without restoring the container
			dropped = append(dropped, k)
			continue
		case hasSecretName(strings.ToUpper(k)) || (loginInURL.MatchString(v) && !strings.HasSuffix(strings.ToUpper(k), "_PROXY")):
			dropped = append(dropped, k)
			continue
		}
		parts := filepath.SplitList(v)
		if left := slices.DeleteFunc(slices.Clone(parts), private); len(left) != len(parts) {
			if len(left) == 0 {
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
