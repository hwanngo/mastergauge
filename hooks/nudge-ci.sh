#!/usr/bin/env bash
# Stop hook: remind the agent to run the gates before declaring done — only when the working tree
# changed since the last reminder. It used to fire on every turn, and each reminder costs the agent
# a whole extra turn, so a question that touched no file paid for one too.
#
# Also wired to SessionStart, where it records the baseline and says nothing.
#
# Guarded against the stop-loop: if `stop_hook_active` is already set (we're here *because* a
# previous Stop hook re-prompted), it never nudges, so the turn can end and the user gets the floor.
set -uo pipefail
command -v jq >/dev/null 2>&1 || exit 0

input="$(cat)"
field() { jq -r "$1" <<<"$input" 2>/dev/null; }
event="$(field '.hook_event_name // "Stop"')"
session="$(field '.session_id // "nosession"' | tr -cd 'A-Za-z0-9_-')"
cwd="$(field '.cwd // empty')"
[ -n "$cwd" ] || cwd="$PWD"

# fingerprint — the git tree id of the working tree as it is on disk, untracked files included.
# A tree id and not `git status`: it does not move when already-reviewed work is committed, it does
# move when a dirty file is edited again, and it sees edits made through Bash as well as Edit.
# The index and the object directory are throwaways, so nothing is written to the user's repo.
fingerprint() (
  cd "$cwd" 2>/dev/null && root="$(git rev-parse --show-toplevel 2>/dev/null)" && cd "$root" || exit 1
  objects="$(cd "$(git rev-parse --git-path objects)" && pwd)" || exit 1
  index="$(git rev-parse --git-path index)"
  tmp="$(mktemp -d)" || exit 1
  trap 'rm -rf "$tmp"' EXIT
  mkdir "$tmp/objects"
  # -p keeps the index's time, by which git knows an edit made in the same second as the commit.
  if [ -f "$index" ]; then cp -p "$index" "$tmp/index" || exit 1; fi
  export GIT_INDEX_FILE="$tmp/index" GIT_OBJECT_DIRECTORY="$tmp/objects"
  export GIT_ALTERNATE_OBJECT_DIRECTORIES="$objects"
  if git add -A 2>/dev/null; then
    git write-tree 2>/dev/null
    exit
  fi
  # One unreadable file or nested repo without commits makes `git add -A` refuse the whole tree.
  # This does move on commit, unlike a tree id: one spare reminder, not one per turn.
  {
    git rev-parse HEAD
    git status --porcelain -uall
    git diff HEAD
    git ls-files -z --others --exclude-standard | xargs -0 cksum
  } 2>/dev/null | cksum
  exit 0
)

now="$(fingerprint)" || now=""
state="${TMPDIR:-/tmp}/mastergauge-nudge.$session"
last="$(cat "$state" 2>/dev/null)" || last=""

if [ "$event" = "SessionStart" ]; then
  # Only the first one counts: compaction fires SessionStart mid-turn, and a fresh baseline there
  # would forget the edits made before it.
  [ -n "$last" ] || printf '%s\n' "$now" 2>/dev/null >"$state"
  exit 0
fi

if [ -n "$now" ]; then
  printf '%s\n' "$now" 2>/dev/null >"$state"
  # No baseline (settings installed before the SessionStart entry existed): compare against HEAD.
  [ -n "$last" ] || last="$(git -C "$cwd" rev-parse 'HEAD^{tree}' 2>/dev/null)" || last=""
  [ "$now" = "$last" ] && exit 0
fi
# Reached with an empty $now only outside a git repo, where "did anything change" has no answer.

[ "$(field '.stop_hook_active // false')" = "true" ] && exit 0

jq -n '{hookSpecificOutput: {hookEventName: "Stop", additionalContext: "Files changed since the last check. If you changed code, run `just ci` (or the stack gates) and show the output before claiming done — evidence before claims."}}'
exit 0
