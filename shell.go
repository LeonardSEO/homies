package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// shellCode is where homies keeps the startup code. It is refreshed at every start, unlike the
// small files that load it, because those also belong to the user of the container.
func shellCode(home, name string) string {
	return filepath.Join(home, ".homies", "shell", strings.TrimPrefix(filepath.Base(name), "."))
}

const shellNote = "# Created by homies. Loads your own startup file, then restores the container.\n"

func quoteSh(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func quoteFish(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, "'", `\'`).Replace(s) + "'"
}

// shellFiles returns startup files that run the user's own files with the real home,
// so paths and plugins resolve, and then put the container environment back.
func shellFiles(realHome, home string) map[string]string {
	real := func(rel string) string { return quoteSh(filepath.Join(realHome, rel)) }
	const reapply = `_homies_env="$("${HOMIES_BIN:-homies}" reapply sh)"`
	// The second call must find nothing left to do: a read-only variable, for example, cannot be put back.
	// History can hold tokens and names of other clients.
	history := `case "${HISTFILE-}" in ` + quoteSh(realHome) + `/*) HISTFILE="$HOME"${HISTFILE#` + quoteSh(realHome) + `}; [ -d "${HISTFILE%/*}" ] || mkdir -p "${HISTFILE%/*}" ;; esac
`
	restore := "HOME=" + quoteSh(home) + "\n" + history + reapply + ` && eval "$_homies_env"
` + reapply + ` && [ -z "$_homies_env" ] || { echo "homies: cannot restore the container environment" >&2; exit 78; }
unset _homies_env _homies_stub
`
	// _homies_stub tells the hook in the user's own files that this shell gets restored.
	enter := shellNote + "_homies_stub=1\nHOME=" + quoteSh(realHome) + "\n"
	source := func(path string) string { return "if [ -r " + path + " ]; then . " + path + "; fi\n" }
	// Ctrl-C or an error must not leave a shell with the real home. Bash can only stop, zsh can still restore.
	bash := func(load string) string {
		return enter + "trap 'exit 78' INT\n" + load + restore + "trap - INT\n"
	}
	zsh := func(zdotdir, load, after string) string {
		return enter + zdotdir + "{\n" + load + "} always {\n_homies_ok=\n{\n" + after + restore + "_homies_ok=1\n} always {\n[ -n \"$_homies_ok\" ] || exit 78\nunset _homies_ok\n}\n}\n"
	}
	files := map[string]string{
		".bashrc":  bash(source(real(".bashrc"))),
		".profile": bash(source(real(".profile"))),
		".bash_profile": bash("for _homies_f in " + real(".bash_profile") + " " + real(".bash_login") + " " + real(".profile") +
			"; do\n  if [ -r \"$_homies_f\" ]; then . \"$_homies_f\"; break; fi\ndone\nunset _homies_f\n"),
		// The user's .zshenv may move the other files with ZDOTDIR. zsh itself must keep reading ours.
		".zshenv": zsh("", source(real(".zshenv")), "_homies_zdotdir=\"${ZDOTDIR:-$HOME}\"\nunset ZDOTDIR\n"),
	}
	for _, f := range []string{".zprofile", ".zshrc", ".zlogin"} {
		files[f] = zsh("ZDOTDIR=\"${_homies_zdotdir:-$HOME}\"\n", source(`"$ZDOTDIR/`+f+`"`), "unset ZDOTDIR\n")
	}
	fish := quoteFish(filepath.Join(realHome, ".config", "fish"))
	files[".config/fish/config.fish"] = shellNote + `# Ctrl-C halfway must not leave a shell with the real home.
function _homies_unfinished --on-event fish_prompt --on-signal INT
    echo "homies: cannot restore the container environment" >&2
    exit 78
end
set -g _homies_stub 1
set -gx HOME ` + quoteFish(realHome) + `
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
or _homies_unfinished
printf '%s\n' $homies_env | source
functions -e _homies_unfinished
set -e _homies_stub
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
