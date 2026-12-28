package main

import (
	"os"
	"path/filepath"
	"regexp"
)

// Some tools read settings from every parent of the current folder. Shared projects live below
// the real home, so these files stay in reach whatever HOME says.
var (
	parentFiles = []string{".npmrc", ".yarnrc", ".yarnrc.yml", ".cargo/config.toml", ".cargo/config"}
	parentLogin = regexp.MustCompile(`(?im)^[^#;\n]*(_auth|_authToken|_password|npmAuthToken|npmAuthIdent|\btoken)\b["']?\s*[=: ]`)
)

// parentLogins returns the files in the real home that hold a login and are in reach from dir.
func parentLogins(realHome, dir string) []string {
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	if real, err := filepath.EvalSymlinks(realHome); err == nil {
		realHome = real
	}
	if _, inside := under(realHome, dir); !inside {
		return nil
	}
	var found []string
	for _, rel := range parentFiles {
		if b, err := os.ReadFile(filepath.Join(realHome, filepath.FromSlash(rel))); err == nil && parentLogin.Match(b) {
			found = append(found, "~/"+rel)
		}
	}
	return found
}
