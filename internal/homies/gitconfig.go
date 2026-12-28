package homies

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

var (
	urlUser    = regexp.MustCompile(`(?i)https?://[^/\s]*@`)
	assignment = regexp.MustCompile(`\b[A-Z][A-Z0-9_]*=`) // in a shell command
	// Git settings that name a file without a login, so an absolute path into the real home is fine.
	gitPathKeys = []string{"core.excludesfile", "core.attributesfile", "core.hookspath", "commit.template"}
)

func gitDir(home string) string { return filepath.Join(home, ".homies", "git") }

// gitCopy is the container's filtered copy of one git config file.
func gitCopy(home, src string) string {
	return filepath.Join(gitDir(home), fmt.Sprintf("%x", sha256.Sum256([]byte(src)))[:16])
}

func gitQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\t", `\t`).Replace(s) + `"`
}

func hasGitLogin(key, value, realHome string, c *Container) bool {
	name := key[strings.LastIndex(key, ".")+1:]
	if hasSecretName(strings.ReplaceAll(strings.ToUpper(name), "-", "_")) || name == "extraheader" || name == "smtppass" ||
		urlUser.MatchString(key) || urlUser.MatchString(value) || loginInURL.MatchString(key) || loginInURL.MatchString(value) ||
		slices.ContainsFunc(assignment.FindAllString(value, -1), func(s string) bool { return hasSecretName(strings.TrimSuffix(s, "=")) }) ||
		strings.Contains(strings.ToLower(value), "password=") {
		return true
	}
	if slices.Contains(gitPathKeys, key) {
		return false
	}
	return slices.ContainsFunc(homePaths(realHome, value), func(rel string) bool { return rel != "." && !isShared(rel, runtime.GOOS, c) })
}

// copyGitConfig writes a copy of src without logins, and of every file it includes.
// Git itself reads the file, so quoting and line endings follow its own rules.
func copyGitConfig(realHome, home, src string, c *Container, seen map[string]bool) error {
	if seen[src] {
		return nil
	}
	seen[src] = true
	dst := gitCopy(home, src)
	if _, err := os.Stat(src); err != nil {
		if err := os.Remove(dst); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	git, err := exec.LookPath("git")
	if err != nil {
		return nil // without git nobody reads the copy
	}
	cmd := exec.Command(git, "config", "--file", src, "--no-includes", "--null", "--list")
	cmd.Env = append(os.Environ(), "GIT_DIR="+os.DevNull) // or git stops in a folder with a broken repository
	list, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("git cannot read %s: %w", src, err)
	}
	var out strings.Builder
	var left []string
	fmt.Fprintf(&out, "# Created by homies from %s, without logins. Changes here are overwritten.\n", src)
	for _, entry := range strings.Split(strings.TrimSuffix(string(list), "\x00"), "\x00") {
		key, value, hasValue := strings.Cut(entry, "\n")
		first, last := strings.Index(key, "."), strings.LastIndex(key, ".")
		if first < 0 {
			continue
		}
		section, name, sub := key[:first], key[last+1:], ""
		if last > first {
			sub = key[first+1 : last]
		}
		if (section == "include" || section == "includeif") && name == "path" {
			if rest, ok := strings.CutPrefix(value, "~/"); ok {
				value = filepath.Join(realHome, rest)
			} else if !filepath.IsAbs(value) {
				value = filepath.Join(filepath.Dir(src), value)
			}
			if err := copyGitConfig(realHome, home, filepath.Clean(value), c, seen); err != nil {
				return err
			}
			value = gitCopy(home, filepath.Clean(value))
			// In the container ~ is another folder, but the repositories are still in the real home.
			if kind, pattern, _ := strings.Cut(sub, ":"); strings.HasPrefix(kind, "gitdir") {
				if rest, ok := strings.CutPrefix(pattern, "~/"); ok {
					sub = kind + ":" + filepath.ToSlash(realHome) + "/" + rest
				} else if rest, ok := strings.CutPrefix(pattern, "./"); ok {
					sub = kind + ":" + filepath.ToSlash(filepath.Dir(src)) + "/" + rest
				}
			}
		} else if hasGitLogin(key, value, realHome, c) {
			left = append(left, section+"."+name) // the middle part can hold the login itself
			continue
		}
		if last > first {
			section += " " + gitQuote(sub)
		}
		fmt.Fprintf(&out, "[%s]\n\t%s", section, name)
		if hasValue {
			out.WriteString(" = " + gitQuote(value))
		}
		out.WriteString("\n")
	}
	if len(left) > 0 {
		slices.Sort(left)
		fmt.Fprintf(&out, "# Left out: %s\n", strings.Join(slices.Compact(left), ", "))
	}
	return replaceIfChanged(dst, out.String())
}
