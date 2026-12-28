#!/bin/bash
# Runs only on a disposable machine: it changes keychain settings.
[ -n "$CI" ] || { echo "CI only"; exit 1; }
cd "$(dirname "$0")"
REAL=$HOME; T=$(cd "$(mktemp -d)" && pwd -P); FAIL=0
clang -w -framework Security -framework CoreFoundation kc.c -o "$T/kc" || exit 1
to() { perl -e 'alarm 15; exec @ARGV' "$@" </dev/null 2>&1; }
check() { if [ "$2" = "$3" ]; then echo "PASS $1"; else echo "FAIL $1: got [$2] want [$3]"; FAIL=1; fi; }
snap() { HOME=$REAL security list-keychains; HOME=$REAL security default-keychain; }
snap > "$T/before"
box() { # name file
  local h=$T/$1 k=$T/$1/Library/Keychains/$2
  mkdir -p "$h/Library/Keychains" "$h/Library/Preferences"
  HOME=$h to security create-keychain -p "pw-$1" "$k"
  HOME=$h to security set-keychain-settings "$k"
  HOME=$h to security list-keychains -d user -s "$k"
  HOME=$h to security default-keychain -d user -s "$k"
  HOME=$h to security unlock-keychain -p "pw-$1" "$k"; echo "[$1/$2] unlock rc=$? $("$T/kc" status "$k")"
}
box a homies.keychain-db; box b homies.keychain-db; box l login.keychain-db
snap > "$T/after"; check "real keychain settings unchanged" "$(diff "$T/before" "$T/after")" ""
(HOME=$T/a to "$T/kc" set A > "$T/sa") & (HOME=$T/b to "$T/kc" set B > "$T/sb") & (HOME=$T/l to "$T/kc" set L > "$T/sl") & wait
check "write a" "$(cat "$T/sa")" 0; check "write b" "$(cat "$T/sb")" 0
check "read a" "$(HOME=$T/a to "$T/kc" get)" A
check "read b" "$(HOME=$T/b to "$T/kc" get)" B
check "real home does not see it" "$(HOME=$REAL to "$T/kc" get)" ERR-25300
for x in a:homies l:login; do n=${x%%:*}; k=$T/$n/Library/Keychains/${x##*:}.keychain-db
  HOME=$T/$n to security lock-keychain "$k"
  echo "[$n] after lock: $(HOME=$T/$n to "$T/kc" status "$k") read=$(HOME=$T/$n to "$T/kc" get)"
  [ $n = a ] && case "$(HOME=$T/a to "$T/kc" get)" in ERR*) echo "PASS locked read refused";; *) echo "FAIL locked read worked"; FAIL=1;; esac
  HOME=$T/$n to security unlock-keychain -p "pw-$n" "$k"; echo "[$n] unlock rc=$? read=$(HOME=$T/$n to "$T/kc" get)"
done
check "a readable after unlock" "$(HOME=$T/a to "$T/kc" get)" A
echo "--- real CLI: gh reads its token from the container keychain"
for n in a b; do mkdir -p "$T/$n/.config/gh"; printf 'github.com:\n    users:\n        u:\n    user: u\n' > "$T/$n/.config/gh/hosts.yml"
  HOME=$T/$n to security add-generic-password -A -s gh:github.com -a "" -w "gho_fake_$n"; done
for n in a b; do check "gh token $n" "$(HOME=$T/$n GH_TOKEN= GITHUB_TOKEN= to gh auth token)" "gho_fake_$n"; done
echo "--- JVM"; J=$(ls -d "$JAVA_HOME"/bin/java "$JAVA_HOME_21_arm64"/bin/java "$JAVA_HOME_17_arm64"/bin/java 2>/dev/null | head -1)
echo "java user.home: $(HOME=$T/a to "$J" -XshowSettings:properties -version | grep 'user.home' | sed "s|$T|CONTAINER|")"
snap > "$T/end"; check "real settings unchanged at end" "$(diff "$T/before" "$T/end")" ""
exit $FAIL
