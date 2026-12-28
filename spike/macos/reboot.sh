#!/bin/bash
# Throwaway container with a fake secret: setup, then sleep or restart, then check, then clean.
cd "$(dirname "$0")" || exit 1
BOX=$HOME/.homies-spike REAL=$HOME K=$HOME/.homies-spike/Library/Keychains/homies.keychain-db
to() { perl -e 'alarm 15; exec @ARGV' "$@" 2>&1; }
snap() { HOME=$REAL security list-keychains; HOME=$REAL security default-keychain; }
case "$1" in
setup)
  [ -e "$BOX" ] && { echo "already set up"; exit 1; }
  mkdir -p "$BOX/Library/Keychains" "$BOX/Library/Preferences"; chmod 700 "$BOX"
  snap > "$BOX/before"
  clang -w -framework Security -framework CoreFoundation kc.c -o "$BOX/kc" || exit 1
  PW=$(openssl rand -hex 32)
  HOME=$BOX to security create-keychain -p "$PW" "$K"
  HOME=$BOX to security set-keychain-settings "$K"
  HOME=$BOX to security list-keychains -d user -s "$K"
  HOME=$BOX to security default-keychain -d user -s "$K"
  echo "add-generic-password -U -s homies-spike-password -a homies -w $PW" | HOME=$REAL to security -i
  HOME=$BOX to "$BOX/kc" set fake-secret
  sysctl -n kern.bootsessionuuid > "$BOX/boot"
  if diff "$BOX/before" <(snap); then echo "PASS real keychain settings unchanged"; else echo "FAIL real keychain settings changed"; fi
  ;;
check)
  echo "restarted since setup: $([ "$(sysctl -n kern.bootsessionuuid)" = "$(cat "$BOX/boot")" ] && echo no || echo yes)"
  echo "last wake: $(pmset -g log 2>/dev/null | grep -E ' Wake  ' | tail -1 | cut -c1-25)"
  echo "before unlock: $(HOME=$BOX to "$BOX/kc" status "$K") read=$(HOME=$BOX to "$BOX/kc" get)"
  PW=$(HOME=$REAL to security find-generic-password -s homies-spike-password -a homies -w)
  echo "unlock-keychain -p $PW $K" | HOME=$BOX to security -i
  R=$(HOME=$BOX to "$BOX/kc" get)
  [ "$R" = fake-secret ] && echo "PASS secret readable" || echo "FAIL secret: $R"
  diff "$BOX/before" <(snap) && echo "PASS real keychain settings unchanged"
  ;;
clean)
  HOME=$REAL to security delete-generic-password -s homies-spike-password -a homies > /dev/null
  rm -rf "$HOME/.homies-spike"; echo "cleaned"
  ;;
*) echo "usage: reboot.sh setup|check|clean" ;;
esac
