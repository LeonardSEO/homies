package homies

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func binDir(home string) string { return filepath.Join(home, ".homies", "bin") }

// BuildHome creates or refreshes a container home. It links shared folders and never
// replaces anything a tool stored in the container.
func BuildHome(realHome, home string, c *Container) error {
	for _, rel := range c.Shared {
		if err := checkShare(realHome, rel); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(home), 0o700); err != nil {
		return err
	}
	unlock, err := lockVault(home) // two starts at once would remove each other's links
	if err != nil {
		return err
	}
	defer unlock()
	dirs := []string{home, binDir(home)}
	if runtime.GOOS == "windows" {
		dirs = append(dirs, filepath.Join(home, "AppData", "Roaming"), filepath.Join(home, "AppData", "Local", "Temp"))
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for _, rel := range []string{".config/git/config", ".gitconfig"} {
		if err := copyGitConfig(realHome, home, filepath.Join(realHome, filepath.FromSlash(rel)), c, seen); err != nil {
			return err
		}
	}
	if runtime.GOOS != "windows" {
		for name, content := range shellFiles(realHome, home, c.Color) {
			if err := replaceIfChanged(shellCode(home, name), content); err != nil {
				return err
			}
		}
	}
	files := generatedFiles(realHome, home)
	for _, rel := range c.Shared {
		if err := share(realHome, home, rel, files, true); err != nil {
			return err
		}
	}
	visible, err := visibleFolders(realHome)
	if err != nil {
		return err
	}
	optional := append(visible, installPaths(runtime.GOOS)...)
	for _, pattern := range []string{".gitignore*", ".gitattributes*", ".gitmessage*"} {
		found, _ := filepath.Glob(filepath.Join(realHome, pattern))
		for _, f := range found {
			optional = append(optional, filepath.Base(f))
		}
	}
	for _, rel := range optional {
		if err := share(realHome, home, rel, files, false); err != nil {
			return err
		}
	}
	for rel, content := range files {
		if behindLink(home, rel) {
			continue
		}
		if err := writeNew(filepath.Join(home, rel), content); err != nil {
			return err
		}
	}
	return nil
}

func checkShare(realHome, rel string) error {
	clean := filepath.Clean(filepath.FromSlash(rel))
	if rel == "" || clean == "." || !filepath.IsLocal(clean) {
		return fmt.Errorf("cannot share %q: use a path inside your home folder", rel)
	}
	first, rest, _ := strings.Cut(filepath.ToSlash(clean), "/")
	if systemFolder(first) && (rest == "" || strings.EqualFold(strings.SplitN(rest, "/", 2)[0], "Keychains")) {
		return fmt.Errorf("cannot share %q: it holds the logins of your main terminal", rel)
	}
	for _, p := range vaultPaths() {
		_, above := under(clean, filepath.FromSlash(p))
		_, below := under(filepath.FromSlash(p), clean)
		if above || below {
			return fmt.Errorf("cannot share %q: the container needs its own %s", rel, p)
		}
	}
	target := filepath.Join(realHome, clean)
	if _, inside := under(target, Root()); inside {
		return fmt.Errorf("cannot share %q: it contains the containers themselves", rel)
	}
	if _, inside := under(Root(), target); inside {
		return fmt.Errorf("cannot share %q: it belongs to homies", rel)
	}
	return nil
}

func visibleFolders(realHome string) ([]string, error) {
	entries, err := os.ReadDir(realHome)
	if err != nil {
		return nil, err
	}
	root, _ := os.Stat(Root())
	var names []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") || systemFolder(e.Name()) {
			continue
		}
		if runtime.GOOS == "windows" && !e.IsDir() {
			continue // old aliases such as "Application Data" lead back to AppData
		}
		info, err := os.Stat(filepath.Join(realHome, e.Name()))
		if err != nil || !info.IsDir() || (root != nil && os.SameFile(info, root)) {
			continue
		}
		names = append(names, e.Name())
	}
	return names, nil
}

// share links home/rel to realHome/rel. When the container already has its own data
// there, a required share fails and an optional one is skipped.
func share(realHome, home, rel string, generated map[string]string, required bool) error {
	rel = filepath.Clean(filepath.FromSlash(rel))
	src, dst := filepath.Join(realHome, rel), filepath.Join(home, rel)
	if _, err := os.Stat(src); err != nil || behindLink(home, rel) {
		return nil
	}
	if have, err := os.Lstat(dst); err == nil {
		if isLink(have) {
			if target, err := os.Readlink(dst); err == nil && samePath(target, src) {
				return nil
			}
			if err := os.Remove(dst); err != nil {
				return err
			}
		} else if want, err := os.Stat(src); err == nil && os.SameFile(have, want) {
			return nil
		} else if onlyOurs(home, dst, generated) {
			if err := RemoveHome(dst); err != nil {
				return err
			}
		} else if required {
			return fmt.Errorf("cannot share %s: the container has its own data in %s", rel, dst)
		} else {
			return nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	if err := makeLink(src, dst); err != nil {
		if _, statErr := os.Stat(dst); statErr == nil {
			return nil // another homies process made it first
		}
		return fmt.Errorf("link %s: %w", rel, err)
	}
	return nil
}

// behindLink reports whether a parent of home/rel is a link, so writing there would reach the real home.
func behindLink(home, rel string) bool {
	for dir := filepath.Dir(filepath.Clean(rel)); dir != "."; dir = filepath.Dir(dir) {
		if info, err := os.Lstat(filepath.Join(home, dir)); err == nil && isLink(info) {
			return true
		}
	}
	return false
}

// Windows reports a junction as an irregular file.
func isLink(info fs.FileInfo) bool { return info.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 }

// onlyOurs reports whether path holds nothing but links and untouched homies files.
func onlyOurs(home, path string, generated map[string]string) bool {
	err := filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil || isLink(info) || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(home, p)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if content, ok := generated[rel]; err != nil || !ok || content != string(b) {
			return errors.New("container data")
		}
		return nil
	})
	return err == nil
}

// RemoveHome deletes a folder. It removes links themselves and never what they point to.
// os.Root refuses to follow a link that another process puts there at the same moment.
func RemoveHome(path string) error {
	root, err := os.OpenRoot(filepath.Dir(path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	return removeIn(root, filepath.Base(path))
}

func removeIn(root *os.Root, path string) error {
	info, err := root.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if isLink(info) || !info.IsDir() {
		if runtime.GOOS == "windows" && info.Mode().IsRegular() && info.Mode().Perm()&0o200 == 0 {
			root.Chmod(path, 0o600)
		}
		return root.Remove(path)
	}
	if info.Mode().Perm()&0o700 != 0o700 {
		if err := root.Chmod(path, 0o700); err != nil {
			return err
		}
	}
	dir, err := root.Open(path)
	if err != nil {
		return err
	}
	entries, err := dir.ReadDir(-1)
	if err := errors.Join(err, dir.Close()); err != nil {
		return err
	}
	for _, e := range entries {
		if err := removeIn(root, filepath.Join(path, e.Name())); err != nil {
			return err
		}
	}
	return root.Remove(path)
}

func writeNew(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = f.WriteString(content)
	return errors.Join(err, f.Close())
}

// generatedFiles returns the container's own versions of files that must read, but never change, the real ones.
func generatedFiles(realHome, home string) map[string]string {
	gitPath := func(rel string) string {
		return gitQuote(gitCopy(home, filepath.Join(realHome, filepath.FromSlash(rel))))
	}
	files := map[string]string{
		".gitconfig": fmt.Sprintf("# Created by homies. Reads your own settings; changes stay in this container.\n[include]\n\tpath = %s\n\tpath = %s\n",
			gitPath(".config/git/config"), gitPath(".gitconfig")),
	}
	if npmrc := safeNpmrc(realHome); npmrc != "" {
		files[".npmrc"] = npmrc
	}
	if runtime.GOOS != "windows" {
		for name := range shellFiles(realHome, home, "") {
			load, quote := ". ", quoteSh
			if filepath.Ext(name) == ".fish" {
				load, quote = "source ", quoteFish
			}
			files[name] = "# Created by homies. Loads your own startup file. You can add lines for this container below.\n" + load + quote(shellCode(home, name)) + "\n"
		}
	}
	return files
}

// safeNpmrc copies only settings that cannot hold a login.
func safeNpmrc(realHome string) string {
	b, err := os.ReadFile(filepath.Join(realHome, ".npmrc"))
	if err != nil {
		return ""
	}
	var out strings.Builder
	for _, line := range strings.Split(string(b), "\n") {
		key, value, ok := strings.Cut(line, "=")
		key, value = strings.TrimSpace(key), strings.Trim(strings.TrimSpace(value), `"'`)
		if !ok {
			continue
		}
		switch {
		case key == "prefix" || key == "cache":
			value = strings.Replace(value, "${HOME}", realHome, 1)
			if strings.HasPrefix(value, "~/") {
				value = filepath.Join(realHome, value[2:])
			}
		case key == "registry" || (strings.HasPrefix(key, "@") && strings.HasSuffix(key, ":registry")):
			if u, err := url.Parse(value); err != nil || u.User != nil || u.RawQuery != "" {
				continue
			}
		default:
			continue
		}
		if !strings.Contains(value, "${") {
			fmt.Fprintf(&out, "%s=%s\n", key, value)
		}
	}
	return out.String()
}
