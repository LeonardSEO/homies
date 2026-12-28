package homies

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// failedName is no valid container name, so nobody can bind it and ssh refuses to start in it.
const failedName = ".failed"

// Terminal color numbers of the prompt mark.
var colorCodes = map[string]int{"blue": 4, "green": 2, "orange": 208, "red": 1, "purple": 5, "pink": 205, "yellow": 3}

// harmless lists what stays when homies itself is gone and only the shell can hide the main logins.
var harmless = []string{"PATH", "HOME", "PWD", "OLDPWD", "SHLVL", "SHELL", "SHELLOPTS", "BASHOPTS", "USER", "LOGNAME", "TERM", "TERM_PROGRAM*",
	"COLORTERM", "LANG", "LC_*", "TMPDIR", "TZ", "EDITOR", "VISUAL", "PS1", "PROMPT", "PROMPT_COMMAND", "FPATH", "_"}

var errNoWindowsHook = errors.New("homies hook does not support Windows and PowerShell yet, use: homies enter <name>")

// failedHome stays empty, so no login ends up in it either.
func failedHome() string { return filepath.Join(Root(), failedName, "empty") }

func buildFailedHome() error {
	bin := binDir(HomeDir(failedName))
	if err := errors.Join(os.MkdirAll(bin, 0o700), os.MkdirAll(failedHome(), 0o500)); err != nil {
		return err
	}
	for _, tool := range sshTools { // ssh ignores HOME
		if err := installWrapper(filepath.Join(bin, tool), "ssh-tool "+tool); err != nil {
			return err
		}
	}
	return nil
}

// HookScript returns the code that a shell evaluates at startup.
func HookScript(shell string) (string, error) {
	script, file, quote, allowed := shHook, "", quoteSh, strings.Join(harmless, "|")
	var parts []string
	switch shell {
	case "zsh":
		file, parts = ".zshenv", zshParts
	case "bash":
		file, parts = ".bashrc", bashParts
	case "fish":
		script, file, quote = fishHook, filepath.Join(".config", "fish", "config.fish"), quoteFish
		allowed = strings.ReplaceAll(allowed, "*", ".*")
	case "pwsh", "powershell":
		return "", errNoWindowsHook
	default:
		return "", fmt.Errorf("unknown shell %q, use zsh, bash or fish", shell)
	}
	if runtime.GOOS == "windows" {
		return "", errNoWindowsHook
	}
	if name := os.Getenv("HOMIES_CONTAINER"); name != "" {
		return stayInside(shell, name), nil
	}
	realHome, err := RealHome()
	if err != nil {
		return "", err
	}
	if err := buildFailedHome(); err != nil {
		fmt.Fprintln(os.Stderr, "homies:", err)
	}
	message := fmt.Sprintf("homies: %s does not work, so this shell can no longer reach your main logins. Repair homies and change folder. "+
		"Removed homies? Then delete its line from %s and open a new terminal.", homiesBin, filepath.Join(realHome, file))
	script = strings.NewReplacer(parts...).Replace(script)
	return strings.NewReplacer("@BIN@", quote(homiesBin), "@CONFIG@", quote(configPath()), "@ALLOWED@", allowed, "@MESSAGE@", quote(message),
		"@HOME@", quote(failedHome()), "@PATH@", quote(binDir(HomeDir(failedName))), "@FAILED@", failedName).Replace(script), nil
}

// stayInside is the hook for a shell that starts inside a container. It does nothing, unless a startup
// file replaced the shell halfway ("exec fish") and the new one still has the real home.
func stayInside(shell, name string) string {
	if !validName.MatchString(name) {
		return ""
	}
	home := HomeDir(name)
	if shell == "fish" {
		return `if not set -q _homies_stub; and test "$HOME" != ` + quoteFish(home) + `
    source ` + quoteFish(shellCode(home, "config.fish")) + `; or exit 78
end
`
	}
	load := ". " + quoteSh(shellCode(home, ".bashrc")) + "\n  return 0"
	if shell == "zsh" { // zsh reads the other startup files from the new HOME by itself
		load = `_homies_env="$(` + quoteSh(homiesBin) + ` reapply sh)" && eval "$_homies_env" && [[ "$HOME" == ` + quoteSh(home) + ` ]] || exit 78
  unset _homies_env`
	}
	return `if [[ -z "${_homies_stub-}" && "$HOME" != ` + quoteSh(home) + ` ]]; then
  ` + load + `
fi
`
}

// change is one variable that homies changed. A nil value means that it was not set.
type change struct{ Main, Here []byte }

func value(env map[string]string, k string) []byte {
	if v, ok := env[k]; ok {
		return []byte(v)
	}
	return nil
}

func sameValue(a, b []byte) bool { return (a == nil) == (b == nil) && string(a) == string(b) }

func envMap(env []string) map[string]string {
	m := map[string]string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		m[k] = v
	}
	return m
}

func envList(m map[string]string) []string {
	var env []string
	for k, v := range m {
		env = append(env, k+"="+v)
	}
	return env
}

// mainEnv takes the container out of the current environment. The rule: what homies changed goes back,
// and what the user changed by hand stays, except logins, paths into a container or into a private
// folder, and the variables that homies always sets itself.
// With atStart the changes come from the user's startup file instead, so all of them belong to the main terminal.
func mainEnv(current map[string]string, saved map[string]change, realHome string, atStart bool) map[string]string {
	if len(saved) == 0 {
		return current
	}
	list, _ := ContainerEnv(envList(current), realHome, failedName, &Container{})
	clean := envMap(list)
	// Wrapper folders are first in PATH. Everything after them is the user's.
	clean["PATH"] = strings.TrimPrefix(clean["PATH"], binDir(HomeDir(failedName))+string(os.PathListSeparator))
	list, _ = ContainerEnv(nil, realHome, failedName, &Container{})
	ours := envMap(list)
	delete(ours, "PATH")

	names := map[string]bool{}
	for k := range current {
		names[k] = true
	}
	for k := range saved {
		names[k] = true
	}
	env := map[string]string{}
	for k := range names {
		s, touched := saved[k]
		_, own := ours[k]
		v := value(clean, k)
		if touched && (own || v == nil || sameValue(value(current, k), s.Here)) {
			v = s.Main
		}
		if atStart && !own && k != "PATH" && !sameValue(value(current, k), s.Here) {
			v = value(current, k)
		}
		if v != nil {
			env[k] = string(v)
		}
	}
	return env
}

// outside translates a folder below the home of a container to the same folder in the real home.
// So "cd ~" leaves the container, and "cd .." from a shared folder does not end up in one.
// Folders that only the container has stay as they are.
func outside(dir, home, realHome string) string {
	info, err := os.Stat(dir)
	if err != nil {
		return dir
	}
	if own, err := os.Stat(home); err == nil && os.SameFile(info, own) {
		return realHome
	}
	if rel, ok := under(home, dir); ok {
		target := filepath.Join(realHome, rel)
		if real, err := os.Stat(target); err == nil && os.SameFile(info, real) {
			return target
		}
	}
	return dir
}

// moveTo changes folder without a trace, so "cd -" still goes back to where the user came from.
func moveTo(shell, dir string) string {
	switch shell {
	case "fish":
		return "builtin cd " + quoteFish(dir) + "\n"
	case "zsh":
		// zsh ignores a new OLDPWD, only a visit to that folder counts.
		return "builtin cd -q -- \"$OLDPWD\" 2>/dev/null; builtin cd -q -- " + quoteSh(dir) + "\n"
	}
	return "_homies_from=\"${OLDPWD-}\"; builtin cd -- " + quoteSh(dir) + " && OLDPWD=\"$_homies_from\"; unset _homies_from\n"
}

// HookEnv returns the commands that bring one shell from its current environment to the one that belongs to cwd.
// The hook adds HOMIES_HOOK_SHELL, HOMIES_HOOK_STATE and HOMIES_HOOK_START to current.
// It can return a script and an error together: that script takes the main logins away.
// It replaces the environment of this process.
func HookEnv(cwd string, current []string) (script string, err error) {
	here := envMap(current)
	shell, state, atStart := here["HOMIES_HOOK_SHELL"], here["HOMIES_HOOK_STATE"], here["HOMIES_HOOK_START"] != ""
	for _, k := range []string{"HOMIES_HOOK_SHELL", "HOMIES_HOOK_STATE", "HOMIES_HOOK_START", "_"} {
		delete(here, k)
	}
	if !slices.Contains([]string{"zsh", "bash", "fish"}, shell) {
		return "", fmt.Errorf("unknown shell %q", shell)
	}
	saved := map[string]change{}
	if state != "" {
		if err := json.Unmarshal([]byte(state), &saved); err != nil {
			return "", err
		}
	}
	for k, c := range saved {
		if shell == "fish" && c.Here == nil && here[k] == "" {
			delete(here, k) // only hides a universal variable, see below
		}
	}
	realHome, err := RealHome()
	if err != nil {
		return "", err
	}
	main := mainEnv(here, saved, realHome, atStart)
	// From here on homies is a program of the main terminal, so nothing of the old container reaches the new one.
	os.Clearenv()
	for k, v := range main {
		os.Setenv(k, v)
	}
	if realHome, err = RealHome(); err != nil {
		return "", err
	}

	move := ""
	if old := string(saved["HOME"].Here); old != "" && !atStart {
		if dir := outside(cwd, old, realHome); dir != cwd {
			cwd, move = dir, moveTo(shell, dir)
		}
	}
	name, mark, keep := "", "", []string(nil)
	target := main
	s, err := Load()
	if err == nil && !filepath.IsAbs(cwd) {
		err = fmt.Errorf("cannot find the current folder %q", cwd)
	}
	if err == nil {
		var c *Container
		if name, c = s.Match(cwd); name != "" {
			if name == string(saved["HOMIES_CONTAINER"].Here) && !atStart {
				return move, nil
			}
			var env []string
			env, err = prepare(name)
			target, keep = envMap(env), c.Keep
			mark = fmt.Sprintf("_homies_mark=%s _homies_color=%d\n", name, colorCodes[c.Color])
		} else if len(saved) == 0 {
			return "", nil
		}
	}
	if err != nil {
		err = fmt.Errorf("%w\nhomies: this shell cannot reach your main logins until that is fixed. Your files are still in %s. After the repair, change folder", err, realHome)
		err = errors.Join(err, buildFailedHome())
		env, _ := ContainerEnv(envList(main), realHome, failedName, &Container{})
		target, mark = envMap(env), "_homies_mark='homies error' _homies_color=1\n"
		target["HOME"] = failedHome()
	}
	if mark == "" {
		mark = "_homies_mark='' _homies_color=''\n"
	}

	saved = map[string]change{}
	for _, m := range []map[string]string{main, target} {
		for k := range m {
			if c := (change{value(main, k), value(target, k)}); !sameValue(c.Main, c.Here) || slices.Contains(keep, k) {
				saved[k] = c
			}
		}
	}
	state = ""
	if len(saved) > 0 {
		b, err := json.Marshal(saved)
		if err != nil {
			return "", err
		}
		state = string(b)
	}

	set, unset, quote := "export %s=%s\n", "unset %s\n", quoteSh
	if shell == "fish" {
		// Only an exported variable hides an exported universal one, which homies must not erase.
		set, unset, quote = "set -gx %s %s\n", "set -eg %[1]s; set -qx %[1]s; and set -gx %[1]s ''\n", quoteFish
		mark = strings.NewReplacer("_homies_mark=", "set -gu _homies_mark ", " _homies_color=", "; set -gu _homies_color ").Replace(mark)
	}
	var out strings.Builder
	for _, k := range slices.Sorted(maps.Keys(here)) {
		if _, ok := target[k]; !ok && identifier.MatchString(k) {
			fmt.Fprintf(&out, unset, k)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(target)) {
		if old, ok := here[k]; identifier.MatchString(k) && (!ok || old != target[k]) {
			fmt.Fprintf(&out, set, k, quote(target[k]))
		}
	}
	if shell == "fish" {
		out.WriteString("set -gu _homies_state " + quote(state) + "\n")
	} else {
		out.WriteString("_homies_state=" + quote(state) + "\n")
	}
	return out.String() + mark + move, err // the state must be right before fish sees the new folder
}

// zsh and bash share this hook. Startup files still run with the main environment, because they expect the
// real home and may export logins. The DEBUG trap switches right before the first command after them.
// _homies_state and _homies_lost hold values of the main terminal, so they are never exported or traced.
const shHook = `if [[ "${_homies_pid-}" != "$$" ]]; then
_homies_pid=$$ _homies_started= _homies_dir= _homies_state= _homies_lost= _homies_mark= _homies_color= _homies_ps1=
_homies_hook() {
  @BEGIN@
  local _homies_out= _homies_code=0
  _homies_dir= # after Ctrl-C the next prompt tries again
  eval "$_homies_lost"
  _homies_lost=
  _homies_out="$(HOMIES_HOOK_SHELL=@SHELL@ HOMIES_HOOK_STATE="$_homies_state" @BIN@ hook-env "$PWD" </dev/null)" || _homies_code=$?
  if [[ "$_homies_code" == 0 || ( "$_homies_code" == 78 && -n "$_homies_out" ) ]]; then
    eval "$_homies_out"
  elif [[ -n "$_homies_state" || -e @BIN@ || -e @CONFIG@ ]]; then
    _homies_block
  fi
  _homies_dir=$PWD
  @END@
}
_homies_block() {
  @LOCAL@
  _homies_lost="unset HOMIES_CONTAINER"$'\n'
  for _homies_k in @EXPORTED@; do
    case "$_homies_k" in
      HOME|PATH) ;;
      @ALLOWED@) continue ;;
    esac
    _homies_lost+="export $_homies_k=@VALUE@"$'\n'
    unset "$_homies_k"
  done
  export HOME=@HOME@ PATH=@PATH@:"$_homies_path" HOMIES_CONTAINER=@FAILED@
  _homies_mark='homies error' _homies_color=1
  printf '%s\n' @MESSAGE@ >&2
}
_homies_check() {
  [[ -n "$_homies_started" ]] || _homies_ready
  [[ "$PWD" == "$_homies_dir" ]] || _homies_hook
}
_homies_prompt() {
  _homies_check
  [[ -z "$_homies_ps1" ]] || PS1="${PS1#"$_homies_ps1"}"
  _homies_ps1=
  if [[ -n "$_homies_mark" ]]; then
    _homies_ps1=@MARK@
    PS1="$_homies_ps1$PS1"
  fi
}
@REST@
fi
`

var zshParts = []string{"@SHELL@", "zsh", "@BEGIN@", `emulate -L zsh
  unsetopt allexport errexit xtrace
  typeset -g +x _homies_state _homies_lost`,
	"@END@", "", "@LOCAL@", "local _homies_k _homies_path=\"$PATH\"", "@EXPORTED@", "${(k)parameters[(R)*export*]}", "@VALUE@", "${(qq)${(P)_homies_k}}",
	"@MARK@", `"%F{$_homies_color}[$_homies_mark]%f "`,
	"@REST@", `typeset -g +x _homies_pid
_homies_cd() { [[ -z "$_homies_started" ]] || _homies_hook; }
_homies_ready() {
  emulate -L zsh
  _homies_started=1
  typeset -ga chpwd_functions precmd_functions preexec_functions
  chpwd_functions=(_homies_cd ${chpwd_functions:#_homies_cd})
  # First the container, last the mark: themes build the prompt in between.
  precmd_functions=(_homies_check ${precmd_functions:#_homies_(check|prompt)} _homies_prompt)
  preexec_functions=(_homies_check ${preexec_functions:#_homies_check}) # after Ctrl-C in the prompt hook
}
_homies_ready
_homies_started=
# shortcut: a DEBUG trap in the user's own startup files replaces this one. Then only the prompt switches, not "zsh -c".
trap '[[ "$ZSH_EVAL_CONTEXT" == file* ]] || { trap - DEBUG; _homies_check; }' DEBUG`}

// bash has no event for a new folder, so cd, pushd and popd get a wrapper. An interactive bash also
// keeps the DEBUG trap, for tools that call "builtin cd".
var bashParts = []string{"@SHELL@", "bash", "@BEGIN@", `[[ "${_homies_pid-}" == "$$" ]] || return 0 # a child shell can inherit functions
  local _homies_opts=$-
  { set +aex; } 2>/dev/null
  export -n _homies_state _homies_lost`,
	"@END@", `_homies_opts=${_homies_opts//[!aex]/}
  [[ -z "$_homies_opts" ]] || set -"$_homies_opts"`,
	"@LOCAL@", `local _homies_k _homies_path="$PATH" IFS=$'\n'`, "@EXPORTED@", "$(compgen -e)", "@VALUE@", `$(printf %q "${!_homies_k}")`,
	"@MARK@", `"\[\e[38;5;${_homies_color}m\][$_homies_mark]\[\e[0m\] "`,
	"@REST@", `export -n _homies_pid # "exec bash" keeps the process number
_homies_arm() {
  if [[ "${PROMPT_COMMAND[*]-}" != *_homies_prompt* ]]; then
    # The test is for a child shell that inherits an exported PROMPT_COMMAND.
    local _homies_cmd='! declare -F _homies_prompt >/dev/null || _homies_prompt'
    if [[ "$(declare -p PROMPT_COMMAND 2>/dev/null)" == "declare -a"* ]] && (( BASH_VERSINFO[0] * 100 + BASH_VERSINFO[1] >= 501 )); then
      PROMPT_COMMAND+=("$_homies_cmd")
    else
      PROMPT_COMMAND="${PROMPT_COMMAND:+$PROMPT_COMMAND$'\n'}$_homies_cmd"
    fi
  fi
}
_homies_ready() {
  _homies_started=1
  local _homies_c
  for _homies_c in cd pushd popd; do
    if declare -F "$_homies_c" >/dev/null; then
      eval "_homies_user_$(declare -f "$_homies_c")"
    else
      eval "_homies_user_$_homies_c() { builtin $_homies_c \"\$@\"; }"
    fi
    eval "function $_homies_c { _homies_user_$_homies_c \"\$@\" && _homies_hook; }"
  done
  _homies_arm
}
_homies_functrace=
[[ $- != *T* ]] || _homies_functrace=1
_homies_old="$(trap -p DEBUG)"
if [[ -n "$_homies_old" ]]; then
  _homies_old=${_homies_old#trap -- }
  eval "_homies_old=${_homies_old% DEBUG}"
fi
# While startup files run, a DEBUG trap of the user is kept for later. It would replace the one below.
trap() {
  if [[ $# -lt 2 || " $* " != *" DEBUG "* ]]; then
    builtin trap "$@"
    return
  fi
  if [[ "$1" == -p ]]; then
    [[ -z "$_homies_old" ]] || printf 'trap -- %q DEBUG\n' "$_homies_old"
    return 0
  fi
  [[ "$1" != -- ]] || shift
  local _homies_t="$1" _homies_s
  shift
  for _homies_s in "$@"; do
    if [[ "$_homies_s" != DEBUG ]]; then
      builtin trap -- "$_homies_t" "$_homies_s"
    elif [[ "$_homies_t" == - ]]; then
      _homies_old=
    else
      _homies_old=$_homies_t
    fi
  done
}
# This sets _homies_after, because a trap that is changed inside a function comes back when it returns.
_homies_traps() {
  local _homies_t=
  unset -f trap
  [[ $- != *i* ]] || _homies_t='_homies_check "$_"'
  [[ -z "$_homies_old" ]] || _homies_t="${_homies_t:+$_homies_t$'\n'}$_homies_old"
  _homies_after="trap - DEBUG"
  [[ -z "$_homies_t" ]] || _homies_after="trap -- $(printf %q "$_homies_t") DEBUG"
  [[ -n "$_homies_functrace" ]] || _homies_after+="; set +T"
}
_homies_arm
# Startup files are the only sources other than $0. bash can find $0 in PATH, then only the end is the same.
_homies_starting='[[ ${#BASH_SOURCE[@]} -gt 0 && "${BASH_SOURCE[${#BASH_SOURCE[@]}-1]}" != "$0" && ( -n "${BASH_EXECUTION_STRING-}" || "${BASH_SOURCE[${#BASH_SOURCE[@]}-1]}" != */"$0" ) ]]'
builtin trap "$_homies_starting"' || { _homies_traps; eval "$_homies_after"; _homies_check; }' DEBUG
# With -T the trap also reaches a first command between ( ).
set -T`}

// fish has no moment between the last startup file and the command of "fish -c", so it switches at once.
// The hook must be the last line of config.fish. An interactive fish looks again at the first prompt.
const fishHook = `if test "$_homies_pid" != "$fish_pid"
    set -gu _homies_pid $fish_pid
    for v in started dir state lost mark color
        set -gu _homies_$v ''
    end
    function _homies_hook
        set -gu _homies_dir '' # after Ctrl-C the next prompt tries again
        printf '%s\n' $_homies_lost | source
        set -gu _homies_lost ''
        set -l _homies_out (HOMIES_HOOK_SHELL=fish HOMIES_HOOK_START="$argv[1]" HOMIES_HOOK_STATE="$_homies_state" @BIN@ hook-env "$PWD" </dev/null)
        set -l _homies_code $status
        if test $_homies_code -eq 0; or test $_homies_code -eq 78 -a -n "$_homies_out"
            printf '%s\n' $_homies_out | source
        else if test -n "$_homies_state"; or test -e @BIN@; or test -e @CONFIG@
            _homies_block
        end
        set -gu _homies_dir "$PWD"
    end
    function _homies_block
        set -gu _homies_lost 'set -eg HOMIES_CONTAINER'
        for k in (set -nx)
            if contains $k HOME PATH; or not string match -qr '^(@ALLOWED@)$' -- $k
                set -ga _homies_lost "set -gx $k "(string escape -- $$k | string join ' ')
            end
            if not string match -qr '^(@ALLOWED@)$' -- $k
                set -eg $k
                set -qx $k; and set -gx $k ''
            end
        end
        set -gx HOME @HOME@
        set -gx PATH @PATH@ $PATH
        set -gx HOMIES_CONTAINER @FAILED@
        set -gu _homies_mark 'homies error'
        set -gu _homies_color 1
        printf '%s\n' @MESSAGE@ >&2
    end
    function _homies_pwd --on-variable PWD
        _homies_hook
    end
    function _homies_check --on-event fish_preexec # after Ctrl-C in the prompt hook
        test "$PWD" = "$_homies_dir"; or _homies_hook
    end
    function _homies_status
        return $argv[1]
    end
    function _homies_prompt --on-event fish_prompt
        if test -z "$_homies_started"
            set -gu _homies_started 1
            _homies_hook start
            functions -q fish_prompt; or function fish_prompt
                echo '> '
            end
            functions -c fish_prompt _homies_user_prompt
            function fish_prompt
                set -l _homies_s $status
                if test -n "$_homies_mark"
                    printf '\e[38;5;%sm[%s]\e[0m ' $_homies_color $_homies_mark
                end
                _homies_status $_homies_s
                _homies_user_prompt
            end
        end
        _homies_check
    end
    _homies_hook
end
`
