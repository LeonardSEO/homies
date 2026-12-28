package homies

import (
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// homePaths returns the paths into base that a value mentions anywhere, relative to base.
func homePaths(base, value string) (rels []string) {
	plain := func(s string) string {
		if runtime.GOOS == "windows" {
			return filepath.ToSlash(s)
		}
		return strings.ReplaceAll(s, `\`, "") // a shell command escapes spaces
	}
	base, value = plain(filepath.Clean(base)), plain(value)
	for i := 0; i+len(base) <= len(value); i++ {
		if !samePath(value[i:i+len(base)], base) {
			continue
		}
		rest := value[i+len(base):]
		if end := strings.IndexAny(rest, " \t\n\"'=:;,<>|&)"); end >= 0 {
			rest = rest[:end]
		}
		if rest == "" || rest[0] == '/' {
			rels = append(rels, path.Clean(strings.TrimLeft(rest, "/")))
		}
	}
	return rels
}

// leadsToMain reports whether a value mentions something private of the main terminal or another container.
func leadsToMain(value, realHome, home string, c *Container) bool {
	value = strings.ReplaceAll(value, home, "")
	return len(homePaths(Root(), value)) > 0 || slices.ContainsFunc(homePaths(realHome, value), func(rel string) bool {
		return rel == "." || !isShared(rel, runtime.GOOS, c)
	})
}
