package homies

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// exitCode carries the exit code of a started command back to main.
type exitCode int

func (e exitCode) Error() string { return fmt.Sprintf("exit code %d", int(e)) }

var openVault = OpenVault // replaced in tests

// prepare refreshes a container and returns its environment. Any error means nothing may start.
func prepare(name string) ([]string, error) {
	s, err := Load()
	if err != nil {
		return nil, err
	}
	c, err := find(s, name)
	if err != nil {
		return nil, err
	}
	realHome, err := RealHome()
	if err != nil {
		return nil, err
	}
	home := HomeDir(name)
	if err := BuildHome(realHome, home, c); err != nil {
		return nil, err
	}
	if err := SetupSSH(home); err != nil {
		return nil, err
	}
	if err := SetupBrowser(home, c); err != nil {
		return nil, err
	}
	if err := openVault(name, home); err != nil {
		return nil, err
	}
	if dir, err := os.Getwd(); err == nil {
		if files := parentLogins(realHome, dir); len(files) > 0 {
			fmt.Fprintf(os.Stderr, "homies: warning: tools that search parent folders, such as npm and yarn, may use your main login in %s from here\n", strings.Join(files, ", "))
		}
	}
	env, _ := ContainerEnv(os.Environ(), realHome, name, c)
	return env, nil
}

// Run starts argv inside a container. On Unix it only returns when that failed.
func Run(name string, argv []string) error {
	env, err := prepare(name)
	if err != nil {
		return err
	}
	return start(argv, env)
}

func start(argv, env []string) error {
	for _, kv := range env {
		if len(kv) > 5 && samePath(kv[:5], "PATH=") {
			os.Setenv("PATH", kv[5:]) // LookPath must search the container's PATH
		}
	}
	path, err := exec.LookPath(argv[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, "homies:", err)
		if errors.Is(err, fs.ErrPermission) {
			return exitCode(126)
		}
		return exitCode(127)
	}
	return Spawn(path, argv, env)
}

// Enter opens the user's shell inside a container.
func Enter(name string) error {
	env, err := prepare(name)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "You are now in %s. Type exit to leave.\n", name)
	return start(shellCommand(), env)
}

func shellCommand() []string {
	if runtime.GOOS != "windows" {
		if sh := os.Getenv("SHELL"); sh != "" {
			return []string{sh}
		}
		return []string{"sh"}
	}
	for _, sh := range []string{"pwsh", "powershell"} {
		if _, err := exec.LookPath(sh); err == nil {
			// PowerShell finds the real profile without HOME, and that file may set tokens.
			return []string{sh, "-NoLogo", "-NoProfile"}
		}
	}
	return []string{"cmd"}
}
