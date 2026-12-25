#!/usr/bin/env bash
# Gate: the Go guards are installed where they can be built, and never cost anyone the bash ones.
#
#   - `init.sh --with-hooks` builds the binary when Go is present, and installs the bash guards always
#   - the installed guard-bash.sh and block-secrets.sh answer from the binary when it runs, and from
#     bash when it is absent or cannot run on this machine
#   - check-sync reports a binary left over from an older pin
#   - the binary exits 0 even when its stdout reader is gone
set -uo pipefail

DIR="$(cd -P "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091 # resolved relative to this file at runtime, same as every other test file
. "$DIR/../lib/assert.sh"
KIT="$(cd -P "$DIR/../.." && pwd)"

tmp="$(cd -P "$(mktemp -d)" && pwd)"
trap 'rm -rf "$tmp"' EXIT

bash_input() { jq -nc --arg c "$1" '{tool_name: "Bash", tool_input: {command: $c}}'; }
decide() { # decide <dir> <hook> <payload> -> deny | allow
  case "$(printf '%s' "$3" | bash "$1/$2.sh" 2>&1)" in *'"deny"'*) echo deny ;; *) echo allow ;; esac
}
PUSH="git push --for""ce origin main"
# The flag in ANSI-C quoting: a real force push that only the Go guard decodes, so it tells the two apart.
# shellcheck disable=SC2016,SC1003 # literal text for the guard to parse
SNEAKY='git push $'"'"'\x2d\x2dfor''ce'"'"' origin main'
ENVFILE='{"tool_name":"Write","tool_input":{"file_path":".env","content":"x"}}'

# --- bash alone: no Go on PATH ---
# A folder of links to every system tool but Go, since some machines keep Go in /usr/bin beside them.
mkdir "$tmp/path" "$tmp/nogo"
ln -s /usr/bin/* /bin/* "$tmp/path/" 2>/dev/null
ln -sf "$(command -v jq)" "$tmp/path/jq"
rm -f "$tmp/path/go"
assert_eq "control: Go is hidden" "" "$(PATH="$tmp/path" command -v go)"
# Nor a prebuilt binary, which a kit that has been packed holds in prebuilt/.
PATH="$tmp/path" MASTERGAUGE_PREBUILT="$tmp/none" bash "$KIT/scripts/init.sh" --target "$tmp/nogo" --with-hooks >"$tmp/log" 2>&1
assert_eq "without Go, init still succeeds" "0" "$?"
assert_contains "and says which guards it installed" "using the bash guards" "$(cat "$tmp/log")"
H="$tmp/nogo/.claude/hooks"
assert_eq "the bash guards deny on their own" "deny deny" "$(decide "$H" guard-bash "$(bash_input "$PUSH")") $(decide "$H" block-secrets "$ENVFILE")"
mkdir "$H/bin"
printf '\177ELF\001\002garbage' >"$H/bin/mastergauge-hook"
chmod +x "$H/bin/mastergauge-hook"
assert_eq "a binary from another platform falls back to bash" "deny deny" "$(decide "$H" guard-bash "$(bash_input "$PUSH")") $(decide "$H" block-secrets "$ENVFILE")"
assert_eq "and still allows an ordinary command, in silence" "" "$(bash_input ls | bash "$H/guard-bash.sh" 2>&1)"

# --- with Go: init builds the binary ---
if command -v go >/dev/null 2>&1 && (cd "$KIT" && go build -o "$tmp/probe" ./cmd/mastergauge-hook) >/dev/null 2>&1; then
  git init -q "$tmp/adopt"
  bash "$KIT/scripts/init.sh" --target "$tmp/adopt" --with-hooks >"$tmp/log" 2>&1
  H="$tmp/adopt/.claude/hooks"
  assert_eq "init builds the binary, stamped with the kit's version" "$(cat "$KIT/VERSION")" "$("$H/bin/mastergauge-hook" --version 2>&1)"
  assert_eq "git never offers it for commit" "" "$(git -C "$tmp/adopt" status --porcelain -uall | grep hooks/bin)"
  assert_eq "the installed guard answers from it" "deny" "$(decide "$H" guard-bash "$(bash_input "$SNEAKY")")"
  assert_eq "and allows an ordinary command, in silence" "" "$(bash_input ls | bash "$H/guard-bash.sh" 2>&1)"
  assert_eq "the write guard denies too" "deny" "$(decide "$H" block-secrets "$ENVFILE")"
  bash "$KIT/scripts/check-sync.sh" --target "$tmp/adopt" >/dev/null 2>&1
  assert_eq "check-sync accepts the fresh install" "0" "$?"
  printf '#!/bin/sh\necho 0.0.1\n' >"$H/bin/mastergauge-hook"
  assert_contains "check-sync reports a binary from an older pin" "built from 0.0.1" "$(bash "$KIT/scripts/check-sync.sh" --target "$tmp/adopt" 2>&1)"
  bash "$KIT/scripts/init.sh" --target "$tmp/adopt" --with-hooks >/dev/null 2>&1
  assert_eq "re-running init replaces it" "$(cat "$KIT/VERSION")" "$("$H/bin/mastergauge-hook" --version 2>&1)"
  mv "$H/bin/mastergauge-hook" "$H/bin/off"
  assert_eq "control: bash alone does not catch that spelling" "allow" "$(decide "$H" guard-bash "$(bash_input "$SNEAKY")")"
else
  ts_skip "the Go rows" "no Go toolchain that can build the kit"
fi

# --- the binary ---
# $MASTERGAUGE_HOOK_BIN is the same override tests/tools/*-go.sh honour, so one environment
# variable points every Go replay at one binary.
BIN="${MASTERGAUGE_HOOK_BIN:-$KIT/bin/mastergauge-hook}"
if command -v go >/dev/null 2>&1 && command -v just >/dev/null 2>&1; then
  (cd "$KIT" && just build >"$tmp/build.log" 2>&1)
  assert_eq "just build exits 0" "0" "$?"
elif [ ! -x "$BIN" ]; then
  # Nothing to check and no way to make it: skip loudly (hard rule 4). Note what is NOT being
  # claimed — this is the one path on which the rows below verify nothing.
  ts_skip "binary rows" "no executable $BIN, and go+just are not both installed to build one"
  ts_report
  exit $?
fi
assert_eq "binary --version is the VERSION file" "$(tr -d '[:space:]' <"$KIT/VERSION")" "$("$BIN" --version 2>/dev/null)"

# SIGPIPE: main.go claims every subcommand ALWAYS exits 0, and Go re-raises SIGPIPE for fd 1
# rather than returning EPIPE, so a write to a stdout whose reader has gone killed the binary with
# rc=141 until main() ignored the signal. `bash hooks/guard-bash.sh` exits 0 on the same shape.
# `| true` makes the reader exit at once; the binary's own startup is orders of magnitude slower,
# which is why the reader is reliably gone first (rc=141 every time before the fix). The deny rows
# below are what keep this from being a vacuous pass: they prove the binary writes on this input.
printf '%s' '{"tool_input":{"command":"git push --force origin main"}}' | "$BIN" guard-bash | true
assert_eq "binary exits 0 when its stdout reader is already gone" "0" "${PIPESTATUS[1]}"

# the row above is only worth something if the binary writes on this input
assert_contains "binary denies that input" '"permissionDecision":"deny"' "$(bash_input "$PUSH" | "$BIN" guard-bash 2>&1)"

ts_report
