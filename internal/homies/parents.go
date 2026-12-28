package homies

import (
	"os"
	"path/filepath"
	"regexp"
)

// Some tools read settings from every parent of the current folder. Shared projects live below
// the real home, so these files stay in reach whatever HOME says.
var (
	parentFiles = []string{".npmrc", ".yarnrc", ".yarnrc.yml", ".cargo/config.toml", ".cargo/config", ".sentryclirc", ".git/config"}
	parentLogin = regexp.MustCompile(`(?im)^[^#;\n]*(_auth|_authToken|_password|npmAuthToken|npmAuthIdent|\btoken)\b["']?\s*[=: ]\s*["']?[^\s"'$]|` + loginInURL.String() + `|://[^/\s:@]{20,}@`) // a token can stand in for the user name
)

// parentLogins returns the files in the real home that hold a login and are in reach from dir.
func parentLogins(realHome, dir string) []string {
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	if real, err := filepath.EvalSymlinks(realHome); err == nil {
		realHome = real
	}
	root, _ := filepath.EvalSymlinks(Root())
	var found []string
	for {
		rel, inside := under(realHome, dir)
		if !inside {
			return found
		}
		_, own := under(root, dir)
		for _, name := range parentFiles {
			if own {
				break
			}
			if b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name))); err == nil && parentLogin.Match(b) {
				found = append(found, filepath.ToSlash(filepath.Join("~", rel, name)))
			}
		}
		if rel == "." {
			return found
		}
		dir = filepath.Dir(dir)
	}
}
