package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const shellNote = "# Created by homies. Loads your own startup file, then restores the container.\n"

func quoteSh(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func quoteFish(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, "'", `\'`).Replace(s) + "'"
}

// shellFiles returns startup files that run the user's own files with the real home,
// so paths and plugins resolve, and then put the container environment back.
func shellFiles(realHome, home string) map[string]string {
	real := func(rel string) string { return quoteSh(filepath.Join(realHome, rel)) }
	restore := "HOME=" + quoteSh(home) + `
_homies_env="$("${HOMIES_BIN:-homies}" reapply sh)" || { echo "homies: cannot restore the container environment" >&2; exit 78; }
eval "$_homies_env"
unset _homies_env
`
	enter := shellNote + "HOME=" + quoteSh(realHome) + "\n"
	source := func(path string) string { return "if [ -r " + path + " ]; then . " + path + "; fi\n" }
	files := map[string]string{
		".bashrc":  enter + source(real(".bashrc")) + restore,
		".profile": enter + source(real(".profile")) + restore,
		".bash_profile": enter + "for _homies_f in " + real(".bash_profile") + " " + real(".bash_login") + " " + real(".profile") +
			"; do\n  if [ -r \"$_homies_f\" ]; then . \"$_homies_f\"; break; fi\ndone\nunset _homies_f\n" + restore,
		// The user's .zshenv may move the other files with ZDOTDIR. zsh itself must keep reading ours.
		".zshenv": enter + source(real(".zshenv")) + "_homies_zdotdir=\"${ZDOTDIR:-$HOME}\"\nunset ZDOTDIR\n" + restore,
	}
	for _, f := range []string{".zprofile", ".zshrc", ".zlogin"} {
		files[f] = enter + "ZDOTDIR=\"${_homies_zdotdir:-$HOME}\"\n" + source(`"$ZDOTDIR/`+f+`"`) + "unset ZDOTDIR\n" + restore
	}
	fish := quoteFish(filepath.Join(realHome, ".config", "fish"))
	files[".config/fish/config.fish"] = shellNote + "set -gx HOME " + quoteFish(realHome) + `
set -a fish_function_path ` + fish + `/functions
set -a fish_complete_path ` + fish + `/completions
for f in ` + fish + `/conf.d/*.fish
    source $f
end
if test -r ` + fish + `/config.fish
    source ` + fish + `/config.fish
end
set -gx HOME ` + quoteFish(home) + `
set -l homies_env ($HOMIES_BIN reapply fish)
or begin
    echo "homies: cannot restore the container environment" >&2
    exit 78
end
printf '%s\n' $homies_env | source
`
	return files
}

var identifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Reapply prints the commands that turn the current environment back into the container's.
func Reapply(shell string) (string, error) {
	name := os.Getenv("HOMIES_CONTAINER")
	s, err := Load()
	if err != nil {
		return "", err
	}
	c := s.Containers[name]
	if c == nil {
		return "", fmt.Errorf("unknown container %q", name)
	}
	realHome, err := RealHome()
	if err != nil {
		return "", err
	}
	env, dropped := ContainerEnv(os.Environ(), realHome, name, c)
	set, unset, quote := "export %s=%s\n", "unset %s\n", quoteSh
	if shell == "fish" {
		set, unset, quote = "set -gx %s %s\n", "set -eg %s\n", quoteFish
	}
	var out strings.Builder
	for _, k := range dropped {
		if identifier.MatchString(k) {
			fmt.Fprintf(&out, unset, k)
		}
	}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		if old, ok := os.LookupEnv(k); identifier.MatchString(k) && (!ok || old != v) {
			fmt.Fprintf(&out, set, k, quote(v))
		}
	}
	return out.String(), nil
}
