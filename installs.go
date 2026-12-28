package main

import (
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// Folders with packages, language versions and caches, relative to the home folder.
// Never add a folder that can also hold a login: list its safe subfolders instead.
var commonInstalls = []string{
	".local/bin", ".local/lib", ".local/share/uv/python", ".local/share/uv/tools", ".local/share/pnpm",
	".local/share/mise/installs", ".local/share/gem/ruby", ".cache/uv", ".cache/pip",
	".cargo/bin", ".cargo/registry", ".cargo/git", ".rustup", ".nvm", ".pyenv", ".rbenv", ".gem/ruby", ".sdkman/candidates",
	".npm/_cacache", ".bun/bin", ".bun/install", ".deno/bin", ".nuget/packages", ".composer/vendor",
	".gradle/caches", ".gradle/wrapper", ".gradle/jdks", ".m2/repository", ".docker/cli-plugins", ".oh-my-zsh",
}

var osInstalls = map[string][]string{
	"darwin": {
		"Library/Python", "Library/pnpm", "Library/Caches/pip", "Library/Caches/Homebrew", "Library/Caches/go-build",
		"Library/Caches/ms-playwright", "Library/Caches/node-gyp", "Library/Caches/deno",
	},
	"linux": {".cache/go-build", ".cache/ms-playwright", ".cache/node-gyp", ".cache/deno"},
	"windows": {
		"AppData/Roaming/npm", "AppData/Roaming/Python", "AppData/Roaming/nvm", "AppData/Roaming/uv/python", "AppData/Roaming/uv/tools",
		"AppData/Local/Programs/Python", "AppData/Local/pip", "AppData/Local/uv/cache", "AppData/Local/pnpm",
		"AppData/Local/go-build", "AppData/Local/ms-playwright",
	},
}

func installPaths(goos string) []string {
	return append(slices.Clone(commonInstalls), osInstalls[goos]...)
}

// systemFolder reports folders that are visible by name but hold application data, including logins.
func systemFolder(name string) bool {
	return strings.EqualFold(name, "Library") || strings.EqualFold(name, "AppData") || (runtime.GOOS == "linux" && name == "snap")
}

// vaultPaths are the places where the system keeps a container's own vault.
func vaultPaths() []string {
	switch runtime.GOOS {
	case "darwin":
		return []string{"Library/Keychains", "Library/Preferences/com.apple.security.plist"}
	case "linux":
		return []string{".local/share/keyrings"}
	}
	return nil
}

// isShared reports whether a path relative to the real home is also visible in the container.
func isShared(rel, goos string, c *Container) bool {
	rel = filepath.ToSlash(rel)
	first, _, _ := strings.Cut(rel, "/")
	if !strings.HasPrefix(first, ".") && !systemFolder(first) {
		return true
	}
	for _, p := range append(installPaths(goos), c.Shared...) {
		if p = filepath.ToSlash(p); rel == p || strings.HasPrefix(rel, p+"/") {
			return true
		}
	}
	return false
}
