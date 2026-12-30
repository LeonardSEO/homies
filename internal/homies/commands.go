// Package homies implements the homies command.
package homies

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
)

// exitRefused means homies stopped before starting anything.
const exitRefused = 78

const usage = `homies: Firefox containers, but for your terminal.

  homies new <name> [--color blue]   create a container
  homies enter <name>                open a shell in a container
  homies run <name> -- <command>     run one command in a container
  homies ssh-key <name>              show the container's SSH key, create it if needed
  homies stop <name>                 lock the container's logins until the next start
  homies ls                          list containers
  homies bind <name> [folder]        open this container in a folder
  homies unbind [folder]             remove that link
  homies hook <zsh|bash|fish>        switch by folder, put this in .zshenv: eval "$(/full/path/to/homies hook zsh)"
  homies share <name> <path>         share an extra path from your home folder
  homies browser <name> firefox      open web links in the Firefox container with the same name (undo: default)
  homies rm <name>                   delete a container and its logins
  homies --version                   show the version
`

// Main runs the command in os.Args and returns its exit code.
func Main(version string) int {
	var err error
	if tool := sshTool(os.Args[0]); tool != "" {
		err = runSSHTool(tool, os.Args[1:])
	} else {
		err = command(version, os.Args[1:], os.Stdin, os.Stdout)
	}
	var code exitCode
	if errors.As(err, &code) {
		return int(code)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "homies:", err)
		return exitRefused
	}
	return 0
}

func command(version string, args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprint(out, usage)
		return nil
	}
	if args[0] == "--version" && len(args) == 1 {
		v := version
		if info, ok := debug.ReadBuildInfo(); ok && v == "" {
			v = info.Main.Version // go install
		}
		fmt.Fprintln(out, "homies", v)
		return nil
	}
	cmd, args := args[0], args[1:]
	if cmd == "reapply" && len(args) == 1 {
		script, err := Reapply(args[0])
		if err == nil {
			fmt.Fprint(out, script)
		}
		return err
	}
	if cmd == "hook" && len(args) == 1 {
		script, err := HookScript(args[0])
		fmt.Fprint(out, script)
		return err
	}
	if cmd == "hook-env" && len(args) == 1 {
		script, err := HookEnv(args[0], os.Environ())
		fmt.Fprint(out, script)
		return err
	}
	if cmd == "check-folder" && len(args) == 1 {
		return checkFolder(args[0], out)
	}
	if cmd == "ssh-tool" && len(args) >= 1 && sshTool(args[0]) != "" {
		return runSSHTool(sshTool(args[0]), args[1:])
	}
	if cmd == "open-tool" {
		return runOpenTool(args)
	}
	if cmd == "enter" && len(args) == 1 {
		return Enter(args[0])
	}
	if cmd == "run" && len(args) >= 2 {
		name, argv := args[0], args[1:]
		if argv[0] == "--" {
			argv = argv[1:]
		}
		if len(argv) == 0 {
			return errors.New("no command given, see: homies help")
		}
		return Run(name, argv)
	}
	if cmd == "rm" && len(args) == 1 { // ask first: the lock below would block every other terminal
		if err := confirmRemove(args[0], in, out); err != nil {
			return err
		}
	}
	if slices.Contains([]string{"new", "bind", "unbind", "share", "browser", "rm"}, cmd) {
		unlock, err := lockStore()
		if err != nil {
			return err
		}
		defer unlock()
	}
	s, err := Load()
	if err != nil {
		return err
	}
	switch {
	case cmd == "ssh-key" && len(args) == 1:
		if _, err := find(s, args[0]); err != nil {
			return err
		}
		key, err := SSHKey(args[0])
		if err == nil {
			fmt.Fprint(out, key)
		}
		return err
	case cmd == "new" && len(args) >= 1:
		return newContainer(s, args[0], args[1:], out)
	case cmd == "ls" && len(args) == 0:
		for _, name := range slices.Sorted(maps.Keys(s.Containers)) {
			c := s.Containers[name]
			fmt.Fprintf(out, "%-20s %-8s %s\n", name, c.Color, strings.Join(c.Dirs, ", "))
		}
		return nil
	case cmd == "bind" && (len(args) == 1 || len(args) == 2):
		return bind(s, args[0], args[1:], out)
	case cmd == "unbind" && len(args) <= 1:
		return bind(s, "", args, out)
	case cmd == "share" && len(args) == 2:
		return shareMore(s, args[0], args[1], out)
	case cmd == "browser" && len(args) == 2:
		return setBrowser(s, args[0], args[1], out)
	case cmd == "stop" && len(args) == 1:
		if _, err := find(s, args[0]); err != nil {
			return err
		}
		return StopVault(HomeDir(args[0]))
	case cmd == "rm" && len(args) == 1:
		return remove(s, args[0], out)
	}
	return errors.New("unknown command or arguments, see: homies help")
}

// checkFolder warns in a shell of "homies enter", which stays in its container on purpose.
func checkFolder(dir string, out io.Writer) error {
	s, err := Load()
	if err != nil {
		return err
	}
	here := os.Getenv("HOMIES_CONTAINER")
	if name, _ := s.Match(dir); name != "" && name != here {
		fmt.Fprintf(out, "homies: this folder opens %s, but this shell stays in %s. Type exit to leave.\n", name, here)
	}
	return nil
}

func find(s *Store, name string) (*Container, error) {
	if c := s.Containers[name]; c != nil {
		return c, nil
	}
	return nil, fmt.Errorf("no container named %q, see: homies ls", name)
}

func newContainer(s *Store, name string, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("new", flag.ContinueOnError)
	color := flags.String("color", colors[len(s.Containers)%len(colors)], strings.Join(colors, ", "))
	if err := flags.Parse(args); err != nil {
		return err
	}
	switch {
	case !validName.MatchString(name):
		return fmt.Errorf("invalid name %q: use lowercase letters, digits and dashes", name)
	case !slices.Contains(colors, *color) || flags.NArg() > 0:
		return fmt.Errorf("pick one color: %s", strings.Join(colors, ", "))
	case s.Containers[name] != nil:
		return fmt.Errorf("container %q already exists", name)
	}
	realHome, err := RealHome()
	if err != nil {
		return err
	}
	home := HomeDir(name)
	if strings.Contains(realHome, `"`) || strings.Contains(home, `"`) {
		return errors.New("home folder path contains a double quote, which shells cannot use")
	}
	dir := filepath.Dir(home)
	if _, err := os.Lstat(dir); err == nil {
		return fmt.Errorf("%s already exists and may hold old logins, move it away first", dir)
	}
	c := &Container{Color: *color}
	if err := BuildHome(realHome, home, c); err != nil {
		return errors.Join(err, RemoveHome(dir))
	}
	s.Containers[name] = c
	if err := s.Save(); err != nil {
		return errors.Join(err, RemoveHome(dir))
	}
	fmt.Fprintf(out, "Created %s (%s). Your installed tools are there, your logins are not.\n", name, c.Color)
	return nil
}

// bind links a folder to a container. An empty name only removes the existing link.
func bind(s *Store, name string, args []string, out io.Writer) error {
	dir := "."
	if len(args) == 1 {
		dir = args[0]
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	info, statErr := os.Stat(dir)
	if name != "" {
		if _, err := find(s, name); err != nil {
			return err
		}
		if statErr != nil || !info.IsDir() {
			return fmt.Errorf("%s is not a folder", dir)
		}
		if dir, err = filepath.EvalSymlinks(dir); err != nil {
			return err
		}
	}
	removed := false
	for _, c := range s.Containers {
		c.Dirs = slices.DeleteFunc(c.Dirs, func(d string) bool {
			other, err := os.Stat(d)
			same := samePath(d, dir) || (err == nil && statErr == nil && os.SameFile(info, other))
			removed = removed || same
			return same
		})
	}
	if name == "" {
		if !removed {
			return fmt.Errorf("%s is not linked to a container", dir)
		}
		fmt.Fprintf(out, "%s no longer opens a container\n", dir)
		return s.Save()
	}
	s.Containers[name].Dirs = append(s.Containers[name].Dirs, dir)
	if err := s.Save(); err != nil {
		return err
	}
	fmt.Fprintf(out, "%s now opens %s\n", dir, name)
	return nil
}

func shareMore(s *Store, name, path string, out io.Writer) error {
	c, err := find(s, name)
	if err != nil {
		return err
	}
	realHome, err := RealHome()
	if err != nil {
		return err
	}
	if filepath.IsAbs(path) {
		rel, ok := under(realHome, path)
		if !ok {
			return fmt.Errorf("%s is outside your home folder, containers can already reach it", path)
		}
		path = rel
	}
	path = filepath.ToSlash(filepath.Clean(path))
	if _, err := os.Stat(filepath.Join(realHome, path)); err != nil {
		return err
	}
	if !slices.Contains(c.Shared, path) {
		c.Shared = append(c.Shared, path)
	}
	if err := BuildHome(realHome, HomeDir(name), c); err != nil {
		return err
	}
	if err := s.Save(); err != nil {
		return err
	}
	fmt.Fprintf(out, "%s now shares %s with your main terminal, including any login stored there\n", name, path)
	return nil
}

func confirmRemove(name string, in io.Reader, out io.Writer) error {
	s, err := Load()
	if err != nil {
		return err
	}
	if _, err := find(s, name); err != nil {
		return err
	}
	if os.Getenv("HOMIES_CONTAINER") == name {
		return fmt.Errorf("leave %s before you delete it", name)
	}
	fmt.Fprintf(out, "This deletes every login in %s. Shared folders stay. Type the name to confirm: ", name)
	answer, _ := bufio.NewReader(in).ReadString('\n')
	if strings.TrimSpace(answer) != name {
		return errors.New("nothing deleted")
	}
	return nil
}

func remove(s *Store, name string, out io.Writer) error {
	if _, err := find(s, name); err != nil {
		return err
	}
	if err := DeleteVault(HomeDir(name)); err != nil {
		return err
	}
	if err := RemoveHome(filepath.Dir(HomeDir(name))); err != nil {
		return err
	}
	delete(s.Containers, name)
	if err := s.Save(); err != nil {
		return err
	}
	fmt.Fprintf(out, "Deleted %s\n", name)
	return nil
}
