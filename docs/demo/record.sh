#!/bin/sh
# Records accounts.png and switch.gif in a throwaway Linux container. From the repo root:
#   GOOS=linux go build -o /tmp/homies-demo/homies .
#   docker run --rm -v "$PWD/docs/demo:/demo" -v /tmp/homies-demo:/build:ro --entrypoint /demo/record.sh ghcr.io/charmbracelet/vhs
# homies is the real program. Only gh is fake: it prints the name it finds in its login file under HOME,
# which is also where the real gh looks for its settings. No account, token or network is involved.
set -eu
apt-get update -qq && apt-get install -y -qq --no-install-recommends tmux >/dev/null 2>&1
export HOME=/home/demo SHELL=/bin/bash
mkdir -p "$HOME" && cd "$HOME"
cp /build/homies /usr/local/bin/homies

cat >/usr/local/bin/gh <<'EOF'
#!/bin/sh
login="$HOME/.config/gh/fake-login"
case "$*" in
"fake-login "*) mkdir -p "${login%/*}" && echo "$2" >"$login" ;;
"api user --jq .login") cat "$login" 2>/dev/null || { echo "not logged in" >&2; exit 1; } ;;
*) echo "fake gh: only for the demo" >&2; exit 1 ;;
esac
EOF
chmod +x /usr/local/bin/gh

echo "PS1='$ '" >.bashrc
# The colors come from tmux. homies itself does not color this screen.
cat >.tmux.conf <<'EOF'
set -g default-terminal "tmux-256color"
set -as terminal-features ",*:RGB"
set -g default-command bash
set -g status off
set -g pane-border-status top
set -g pane-border-format " #{pane_title} "
set -g pane-border-style "fg=#ffffff"
set -g pane-active-border-style "fg=#ffffff"
set -g allow-set-title off
EOF

homies new acme --color blue
homies new globex --color orange
gh fake-login you
homies run acme -- gh fake-login you-at-acme
homies run globex -- gh fake-login you-at-globex

tmux new-session -d -x 52 -y 16
tmux split-window -v -l 11
tmux split-window -v -l 5
tmux select-pane -t 0 -T "your normal terminal" -P "bg=#202329,fg=#f3f4f6"
tmux select-pane -t 1 -T "terminal for acme" -P "bg=#10294d,fg=#dbeafe"
tmux select-pane -t 2 -T "terminal for globex" -P "bg=#4a2508,fg=#ffedd5"
tmux select-pane -t 0
cd /demo && vhs still.tape
rm still.gif
tmux kill-server

cd "$HOME" && mkdir -p work/acme work/globex personal
homies bind acme work/acme && homies bind globex work/globex
echo 'eval "$(/usr/local/bin/homies hook bash)"' >>.bashrc
cd /demo && vhs switch.tape
