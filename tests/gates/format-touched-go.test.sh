#!/usr/bin/env bash
# Gate: the Go build of the format-touched hook answers as the bash one does. It runs every row of
# format-touched.test.sh on it, then both versions on each combination of installed tools, comparing what
# they say, what they run and what they leave on disk.
set -uo pipefail

DIR="$(cd -P "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091 # resolved relative to this file at runtime
. "$DIR/../lib/assert.sh"
KIT="$(cd -P "$DIR/../.." && pwd)"

if ! command -v go >/dev/null 2>&1; then
  ts_skip "format-touched in Go" "go not available"
  ts_report
  exit 0
fi
TMP="$(cd -P "$(mktemp -d)" && pwd)"
trap 'rm -rf "$TMP"' EXIT
mkdir -p "$TMP/bash" "$TMP/go/bin"
cp "$KIT/hooks/format-touched.sh" "$TMP/bash/"
cp "$KIT/hooks/format-touched.sh" "$TMP/go/"
(cd "$KIT" && go build -o "$TMP/go/bin/mastergauge-hook" ./cmd/mastergauge-hook)
assert_eq "the hook builds" "0" "$?"

rows="$(FORMAT_HOOK="$TMP/go/format-touched.sh" bash "$DIR/format-touched.test.sh" 2>&1)"
assert_eq "every row of format-touched.test.sh passes on it" "" "$(grep -A3 FAIL <<<"$rows")"
assert_contains "control: the rows ran, on the Go build" "ok   the Go build needs no jq" "$rows"

# --- both versions, on each combination of tools ---------------------------------------------------
mkdir "$TMP/sys"
for t in jq git; do ln -s "$(command -v "$t")" "$TMP/sys/$t"; done
# tool <file> — a stand-in that logs its arguments and does as $TOOL_DOES says
tool() {
  mkdir -p "$(dirname "$1")"
  cat >"$1" <<'STUB'
#!/bin/sh
echo "$(basename "$0") $*" >>"$TOOL_LOG"
case "$*" in *--version*) exit "${PROBE:-0}" ;; esac
for last in "$@"; do case "$last" in /*.??*) file="$last" ;; esac; done
case "$TOOL_DOES" in
change) echo formatted >"$file" ;;
fail) printf '\n  one\n\ntwo "2"\n three\nfour\nfive\n' >&2; exit 3 ;;
killed) kill -TERM $$ ;;
esac
STUB
  chmod +x "$1"
}
# state <version> <file> <PATH tools> <local tool, or -> <TOOL_DOES> <PROBE> — a fresh project, two edits
state() {
  local w="$TMP/work.${2//\//_}" t=""
  local p="$w/p"
  rm -rf "$w"
  mkdir -p "$p/pkg/src" "$p/.venv" "$w/flags" "$w/path"
  : >"$w/tool.log"
  git init -q "$p"
  : >"$p/pyproject.toml"
  echo '{}' >"$p/pkg/package.json"
  mkdir -p "$(dirname "$p/$2")"
  echo original >"$p/$2"
  for t in $3; do tool "$w/path/$t"; done
  if [ "$4" != - ]; then tool "$p/$4"; fi
  for _ in 1 2; do
    # stderr is dropped: bash writes "Terminated" there for a formatter that was killed
    jq -nc --arg f "$p/$2" '{session_id: "s", tool_input: {file_path: $f}}' |
      TOOL_LOG="$w/tool.log" TOOL_DOES="$5" PROBE="$6" TMPDIR="$w/flags" \
        PATH="$w/path:$TMP/sys:/usr/bin:/bin" bash "$TMP/$1/format-touched.sh" 2>/dev/null | jq -S .
    echo "rc ${PIPESTATUS[1]}"
  done
  cat "$w/tool.log" "$p/$2"
  (cd "$p" && find . -path ./.git -prune -o -print | LC_ALL=C sort)
}
compare() {
  local a="" b=""
  a="$(state bash "$@")"
  b="$(state go "$@")"
  case "$b" in *mastergauge:*) echo spoke ;; esac
  if [ "$a" = "$b" ]; then echo same; else printf 'DIFFERS: %s\n%s\n' "$*" "$(diff <(printf '%s' "$a") <(printf '%s' "$b"))"; fi
}
# one job per file; $2 is what the tools do, $3 the project's own tool that suits the file
combinations() {
  local tools="" own="" does=""
  for tools in "" "ruff biome gofumpt" "uv pnpm" "uv pnpm ruff biome"; do
    for own in - $3; do
      for does in $2; do compare "$1" "$tools" "$own" "$does" 0; done
    done
  done
  compare "$1" "uv pnpm" - change 1
  compare "$1" "uv pnpm ruff biome" - change 1
}
combinations a.py "change fail killed nothing" ".venv/bin/ruff" >"$TMP/1.out" &
combinations pkg/src/a.ts "change fail killed nothing" "pkg/node_modules/.bin/biome" >"$TMP/2.out" &
combinations b.json "change" "pkg/node_modules/.bin/biome" >"$TMP/3.out" &
combinations pkg/x.jsonc "change fail" "" >"$TMP/4.out" &
combinations a.go "change fail" "" >"$TMP/5.out" &
combinations .mastergauge/a.py "change" ".venv/bin/ruff" >"$TMP/6.out" &
combinations a.md "change" "" >"$TMP/7.out" &
wait
assert_eq "both versions do the same with every combination of tools" "" "$(cat "$TMP"/?.out | grep -vxE 'same|spoke')"
assert_eq "control: that was over 90 projects, and most had something to report" "yes yes" \
  "$([ "$(cat "$TMP"/?.out | grep -cx same)" -gt 90 ] && echo yes) $([ "$(cat "$TMP"/?.out | grep -cx spoke)" -gt 60 ] && echo yes)"

ts_report
