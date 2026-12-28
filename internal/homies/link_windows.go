package homies

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// makeLink uses a junction for folders and a hard link for files. Symbolic links need extra rights on Windows.
func makeLink(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return os.Link(src, dst)
	}
	if strings.Contains(src+dst, "%") {
		return fmt.Errorf("a path with %% is not supported: %s", src)
	}
	cmd := exec.Command("cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: fmt.Sprintf(`cmd.exe /d /c mklink /J "%s" "%s"`, dst, src)}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("mklink: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
