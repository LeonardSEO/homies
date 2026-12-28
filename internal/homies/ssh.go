package homies

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

// OpenSSH asks the system for the home folder and ignores HOME, so these names lead to homies first.
var sshTools = []string{"ssh", "scp", "sftp", "ssh-keygen"}

func sshConfig(home string) string { return filepath.Join(home, ".homies", "ssh_config") }

func sshKey(home string) string { return filepath.Join(home, ".ssh", "id_ed25519") }

// SetupSSH gives a container its own SSH settings, keys and known hosts, without an agent.
func SetupSSH(home string) error {
	quote := func(p string) string { return `"` + filepath.ToSlash(p) + `"` }
	own := filepath.Join(home, ".ssh", "config")
	include := quote(own)
	if drive := filepath.VolumeName(own); len(drive) == 2 {
		// The ssh of Git for Windows only knows /c/Users as a full path. Each ssh skips the form it cannot find.
		include += "\nInclude " + quote("/"+strings.ToLower(drive[:1])+own[2:])
	}
	config := fmt.Sprintf(`# Created by homies. Put your own settings in .ssh/config of this container.
Include %s
Host *
	IdentityFile %s
	IdentitiesOnly yes
	IdentityAgent none
	UserKnownHostsFile %s
`, include, quote(sshKey(home)), quote(filepath.Join(home, ".ssh", "known_hosts")))
	if err := replaceIfChanged(sshConfig(home), config); err != nil {
		return err
	}
	if !behindLink(home, filepath.Join(".ssh", "config")) {
		note := "# SSH settings of this container. Write full paths: ssh reads ~ as your main home folder.\n"
		if err := writeNew(own, note); err != nil {
			return err
		}
	}
	for _, tool := range sshTools {
		if err := installWrapper(filepath.Join(binDir(home), tool), "ssh-tool "+tool); err != nil {
			return err
		}
	}
	return nil
}

// installWrapper makes dst start homies with the given subcommand. On Windows homies looks at its own name instead.
func installWrapper(dst, subcommand string) error {
	tmp := fmt.Sprintf("%s.%d", dst, os.Getpid())
	if runtime.GOOS != "windows" {
		// Not a link: a shell skips a broken link and would find the ssh of the main terminal.
		script := "#!/bin/sh\nexec " + quoteSh(homiesBin) + " " + subcommand + " \"$@\"\n"
		if have, err := os.ReadFile(dst); err == nil && string(have) == script {
			return nil
		}
		defer os.Remove(tmp)
		if err := os.WriteFile(tmp, []byte(script), 0o700); err != nil {
			return err
		}
		return os.Rename(tmp, dst)
	}
	dst += ".exe"
	want, err := os.Stat(homiesBin)
	if err != nil {
		return err
	}
	have, haveErr := os.Stat(dst)
	if haveErr == nil && (os.SameFile(have, want) || have.Size() == want.Size() && !have.ModTime().Before(want.ModTime())) {
		return nil
	}
	if err := os.Link(homiesBin, tmp); err != nil {
		if err := copyFile(homiesBin, tmp); err != nil { // another drive
			return err
		}
	}
	defer os.Remove(tmp)
	if err := os.Rename(tmp, dst); err != nil && !fileExists(dst) {
		return err // an older wrapper that is in use still works
	}
	return nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o700)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

// sshTool reports which wrapped tool homies was started as, or "".
func sshTool(arg0 string) string {
	name := strings.TrimSuffix(strings.ToLower(filepath.Base(arg0)), ".exe")
	if slices.Contains(sshTools, name) {
		return name
	}
	return ""
}

var (
	keygenFile   = regexp.MustCompile(`^-[A-Za-z]*f`)
	keygenNoHome = regexp.MustCompile(`^-[YAQ]`)
)

// runSSHTool starts the real tool with the settings of the current container.
func runSSHTool(tool string, args []string) error {
	name := os.Getenv("HOMIES_CONTAINER")
	if !validName.MatchString(name) {
		return fmt.Errorf("%s from a container was started outside that container", tool)
	}
	home := HomeDir(name)
	if tool == "ssh-keygen" {
		if !slices.ContainsFunc(args, keygenFile.MatchString) && !slices.ContainsFunc(args, keygenNoHome.MatchString) {
			return fmt.Errorf("ssh-keygen would use the keys of your main terminal. Run: homies ssh-key %s, or add -f with a full path", name)
		}
	} else {
		args = append([]string{"-F", sshConfig(home)}, args...)
	}
	path, err := realTool(tool, home)
	if err != nil {
		return err
	}
	return Spawn(path, append([]string{path}, args...), os.Environ())
}

// realTool finds a tool while skipping the wrappers of the container.
func realTool(tool, home string) (string, error) {
	old := os.Getenv("PATH")
	defer os.Setenv("PATH", old)
	dirs := slices.DeleteFunc(filepath.SplitList(old), func(d string) bool {
		_, ours := under(Root(), d)
		return ours || samePath(d, binDir(home)) || strings.HasSuffix(filepath.Clean(d), binDir("")) // also when HOMIES_ROOT changed
	})
	os.Setenv("PATH", strings.Join(dirs, string(os.PathListSeparator)))
	return exec.LookPath(tool)
}

// SSHKey returns the public key of a container and creates the pair when there is none.
func SSHKey(name string) (string, error) {
	home := HomeDir(name)
	key := sshKey(home)
	if _, err := os.Lstat(key); errors.Is(err, os.ErrNotExist) {
		if behindLink(home, filepath.Join(".ssh", "id_ed25519")) {
			return "", fmt.Errorf("%s shares .ssh with your main terminal, create the key there", name)
		}
		if err := os.MkdirAll(filepath.Dir(key), 0o700); err != nil {
			return "", err
		}
		keygen, err := realTool("ssh-keygen", home)
		if err != nil {
			return "", err
		}
		if out, err := exec.Command(keygen, "-q", "-t", "ed25519", "-N", "", "-C", "homies-"+name, "-f", key).CombinedOutput(); err != nil {
			return "", fmt.Errorf("ssh-keygen: %w: %s", err, out)
		}
	}
	b, err := os.ReadFile(key + ".pub")
	return string(b), err
}
