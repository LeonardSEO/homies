package homies

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const firefoxAddon = "https://addons.mozilla.org/firefox/addon/open-url-in-container/"

var webLink = regexp.MustCompile(`(?i)^https?://`)

// browserTool is the command that opens links on this system.
func browserTool() string {
	if runtime.GOOS == "darwin" {
		return "open"
	}
	return "xdg-open"
}

// BrowserURL makes a link that the Firefox extension opens in the container with this name.
func BrowserURL(container, link string) string {
	return "ext+container:name=" + url.QueryEscape(container) + "&url=" + url.QueryEscape(link)
}

func setBrowser(s *Store, name, choice string, out io.Writer) error {
	if runtime.GOOS == "windows" {
		return errors.New("homies browser is not supported yet on Windows")
	}
	c, err := find(s, name)
	if err != nil {
		return err
	}
	switch choice {
	case "firefox":
		c.Browser = choice
	case "default":
		c.Browser = ""
	default:
		return fmt.Errorf("unknown browser %q, pick firefox or default", choice)
	}
	if err := s.Save(); err != nil {
		return err
	}
	if err := SetupBrowser(HomeDir(name), c); err != nil {
		return err
	}
	if c.Browser == "" {
		fmt.Fprintf(out, "Links from %s now open in your default browser\n", name)
		return nil
	}
	fmt.Fprintf(out, "Links from %s now open in the Firefox container %s.\nFirefox needs this extension: %s\n", name, name, firefoxAddon)
	return nil
}

// SetupBrowser adds or removes the wrapper that sends links to Firefox.
func SetupBrowser(home string, c *Container) error {
	wrapper := filepath.Join(binDir(home), browserTool())
	if c.Browser == "firefox" {
		return installWrapper(wrapper, "open-tool")
	}
	if err := os.Remove(wrapper); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// runOpenTool sends a single web link to Firefox and leaves everything else to the real tool.
func runOpenTool(args []string) error {
	name, realHome := os.Getenv("HOMIES_CONTAINER"), os.Getenv("HOMIES_REAL_HOME")
	if !validName.MatchString(name) || realHome == "" {
		return fmt.Errorf("%s from a container was started outside that container", browserTool())
	}
	home := HomeDir(name)
	if len(args) == 1 && webLink.MatchString(args[0]) {
		if err := openFirefox(BrowserURL(name, args[0]), realHome, home); err != nil {
			return fmt.Errorf("cannot open Firefox (%w). Open this link yourself, in the Firefox container %s:\n%s", err, name, args[0])
		}
		return nil
	}
	path, err := realTool(browserTool(), home)
	if err != nil {
		return err
	}
	if os.Getenv("BROWSER") == browserTool() {
		os.Unsetenv("BROWSER") // xdg-open may start it, and would come back here forever
	}
	return Spawn(path, append([]string{path}, args...), os.Environ())
}

func openFirefox(link, realHome, home string) error {
	tool, args := "firefox", []string{link}
	if runtime.GOOS == "darwin" {
		tool, args = "open", []string{"-a", "Firefox", link}
	}
	path, err := realTool(tool, home)
	if err != nil {
		return err
	}
	cmd := exec.Command(path, args...) // its output is dropped, because it may repeat the link
	cmd.Env = firefoxEnv(realHome)
	if runtime.GOOS == "darwin" {
		return cmd.Run()
	}
	// The first Firefox stays in the foreground, while the tool that opened the link waits for us.
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(2 * time.Second):
		return nil
	}
}

// firefoxEnv is the environment without the container: another HOME would start another Firefox profile.
func firefoxEnv(realHome string) []string {
	env := []string{"HOME=" + realHome}
	for _, kv := range os.Environ() {
		k, v, _ := strings.Cut(kv, "=")
		switch {
		case k == "PATH":
			var dirs []string
			for _, d := range filepath.SplitList(v) {
				if _, ours := under(Root(), d); !ours {
					dirs = append(dirs, d)
				}
			}
			env = append(env, "PATH="+strings.Join(dirs, string(os.PathListSeparator)))
		case k == "HOME" || k == "BROWSER" || k == "GIT_SSH_COMMAND" || k == "JAVA_TOOL_OPTIONS" || strings.HasPrefix(k, "HOMIES_"),
			runtime.GOOS == "linux" && (k == "DBUS_SESSION_BUS_ADDRESS" || k == "XDG_RUNTIME_DIR"),
			strings.Contains(v, Root()), hasSecretName(strings.ToUpper(k)):
		default:
			env = append(env, kv)
		}
	}
	// shortcut: assumes the runtime folder of systemd, pass the original values along if another system needs it.
	// Without the user's own bus, Firefox may not find the window that is already open.
	if dir := fmt.Sprintf("/run/user/%d", os.Getuid()); runtime.GOOS == "linux" && fileExists(dir) {
		env = append(env, "XDG_RUNTIME_DIR="+dir, "DBUS_SESSION_BUS_ADDRESS=unix:path="+dir+"/bus")
	}
	return env
}
