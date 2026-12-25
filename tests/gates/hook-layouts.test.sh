#!/usr/bin/env bash
# Gate: the advisory hooks in layouts other than "one plain clone, cwd at its root".
#
# Each of these was silent or wrong: the formatter rewrote files the project excludes and left a
# uv.lock and .venv behind from probing; the Stop reminder fired every turn when `git add -A` could
# not index the tree; the auditor said nothing for a repo under a directory named standards/ or in a
# nested worktree; and the rules were not injected when the session's cwd was a subdirectory.
set -uo pipefail

DIR="$(cd -P "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091 # resolved relative to this file at runtime
. "$DIR/../lib/assert.sh"
# shellcheck disable=SC1091 # as above
. "$DIR/../lib/mastergauge.sh"
KIT="$(cd -P "$DIR/../.." && pwd)"

for t in git jq; do
  if ! command -v "$t" >/dev/null 2>&1; then
    ts_skip "hook-layouts" "$t not available"
    ts_report
    exit 0
  fi
done
TMP="$(cd -P "$(mktemp -d)" && pwd)"
trap 'rm -rf "$TMP"' EXIT
export TMPDIR="$TMP/tmp"
mkdir "$TMPDIR"

newrepo() {
  mkdir -p "$1"
  git init -q "$1"
  git -C "$1" config user.email "mastergauge-test@example.invalid"
  git -C "$1" config user.name "mastergauge test"
}
edited() { # edited <hook> <file> — send the hook one PostToolUse event for <file>
  jq -n --arg p "$2" '{hook_event_name: "PostToolUse", session_id: "s", tool_input: {file_path: $p}}' |
    bash "$KIT/hooks/$1"
}

# --- format-touched -------------------------------------------------------------------------------
if command -v uv >/dev/null 2>&1; then
  newrepo "$TMP/py"
  printf '[project]\nname = "x"\nversion = "0"\nrequires-python = ">=3.10"\n' >"$TMP/py/pyproject.toml"
  printf 'x  =  1\n' >"$TMP/py/a.py"
  edited format-touched.sh "$TMP/py/a.py" >/dev/null 2>&1
  assert_eq "probing for ruff leaves no uv.lock or .venv behind" "a.py pyproject.toml " \
    "$(cd "$TMP/py" && find . -mindepth 1 -maxdepth 1 ! -name .git | sed 's#^\./##' | LC_ALL=C sort | tr '\n' ' ')"
else
  ts_skip "probing for ruff leaves no files behind" "uv not available"
fi

newrepo "$TMP/ex"
mkdir -p "$TMP/ex/.venv/bin"
: >"$TMP/ex/pyproject.toml"
# shellcheck disable=SC2016 # source for the stub, expanded when it runs
printf '#!/bin/sh\necho "$*" >>"%s"\n' "$TMP/ruff.log" >"$TMP/ex/.venv/bin/ruff"
chmod +x "$TMP/ex/.venv/bin/ruff"
echo 'x = 1' >"$TMP/ex/a.py"
edited format-touched.sh "$TMP/ex/a.py" >/dev/null
assert_eq "every ruff call honours the project's excludes" "2 2" \
  "$(grep -c . "$TMP/ruff.log") $(grep -c -- --force-exclude "$TMP/ruff.log")"

# --- nudge-ci -------------------------------------------------------------------------------------
nudge() { # nudge <event>
  jq -n --arg e "$1" --arg c "$TMP/nest" '{hook_event_name: $e, session_id: "n", cwd: $c}' |
    bash "$KIT/hooks/nudge-ci.sh"
}
newrepo "$TMP/nest"
echo a >"$TMP/nest/a"
git -C "$TMP/nest" add a
git -C "$TMP/nest" commit -q -m init
git init -q "$TMP/nest/inner" # a nested repo with no commits: `git add -A` refuses the whole tree
nudge SessionStart
assert_eq "no reminder when nothing changed, nested empty repo or not" "" "$(nudge Stop)"
echo b >"$TMP/nest/a"
assert_contains "a real edit there is still noticed" "just ci" "$(nudge Stop)"
assert_eq "and only once" "" "$(nudge Stop)"
echo new >"$TMP/nest/untracked"
assert_contains "so is a new file" "just ci" "$(nudge Stop)"

# git tells an edit made in the second of the commit, to the same length, only by the index's own time.
newrepo "$TMP/racy"
git -C "$TMP/racy" config core.trustctime false # the test can set a file's mtime but not its ctime
echo a >"$TMP/racy/a"
touch -t 202601010000 "$TMP/racy/a"
git -C "$TMP/racy" add a
git -C "$TMP/racy" commit -q -m init
touch -t 202601010000 "$TMP/racy/.git/index"
stop() { jq -n --arg e "$1" --arg c "$TMP/racy" '{hook_event_name: $e, session_id: "racy", cwd: $c}' | bash "$KIT/hooks/nudge-ci.sh"; }
stop SessionStart
echo b >"$TMP/racy/a"
touch -t 202601010000 "$TMP/racy/a"
assert_contains "an edit in the second of the commit is noticed" "just ci" "$(stop Stop)"

# --- audit-touched --------------------------------------------------------------------------------
mkaudit() { # mkaudit <dir> — a repo that ships the auditor and one malformed standard
  newrepo "$1"
  mkdir -p "$1/standards/practices"
  add_mastergauge_source "$1"
  printf 'no title here\n' >"$1/standards/practices/bad.md"
}
mkaudit "$TMP/plain"
assert_contains "control: a malformed standard is reported" "practices/bad.md" \
  "$(edited audit-touched.sh "$TMP/plain/standards/practices/bad.md")"
mkaudit "$TMP/standards/kit"
assert_contains "also when the repo sits under a directory named standards/" "practices/bad.md" \
  "$(edited audit-touched.sh "$TMP/standards/kit/standards/practices/bad.md")"
git -C "$TMP/plain" add -A
git -C "$TMP/plain" commit -q -m init
git -C "$TMP/plain" worktree add -q "$TMP/plain/.claude/worktrees/w"
assert_contains "and in a worktree nested inside the repo" "practices/bad.md" \
  "$(edited audit-touched.sh "$TMP/plain/.claude/worktrees/w/standards/practices/bad.md")"

# --- mastergauge-context --------------------------------------------------------------------------
newrepo "$TMP/ctx"
mkdir -p "$TMP/ctx/sub/deep"
printf '# A\n\n## Hard rules\n\n1. ROOTRULE\n' >"$TMP/ctx/AGENTS.md"
context() { jq -n --arg c "$1" '{hook_event_name: "SessionStart", cwd: $c}' | bash "$KIT/hooks/mastergauge-context.sh"; }
assert_contains "control: the rules are injected at the root" "ROOTRULE" "$(context "$TMP/ctx")"
assert_contains "and from a subdirectory" "ROOTRULE" "$(context "$TMP/ctx/sub/deep")"
printf '# Sub\n\nlocal notes\n' >"$TMP/ctx/sub/AGENTS.md"
assert_contains "and past a nested AGENTS.md that has no hard rules" "ROOTRULE" "$(context "$TMP/ctx/sub")"

ts_report
