#!/usr/bin/env bash
# The warn-only hooks must earn the context they spend: nudge-ci speaks only when the working tree
# changed since it last spoke, audit-touched checks only the file that was edited, and the settings
# template injects the hard rules once per session rather than on every prompt.
set -uo pipefail

DIR="$(cd -P "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091 # resolved relative to this file at runtime, same as every other test file
. "$DIR/../lib/assert.sh"
KIT="$(cd -P "$DIR/../.." && pwd)"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
export TMPDIR="$TMP" # the hook's per-session state lands here, not in the real temp dir

# --- nudge-ci -----------------------------------------------------------------------------------
R="$TMP/repo"
mkdir -p "$R/sub"
git -C "$R" init -q
git -C "$R" config user.email t@example.com
git -C "$R" config user.name t
printf 'one\n' >"$R/a.txt"
git -C "$R" add -A
git -C "$R" commit -qm init

nudge() { # <event> <session> [stop_hook_active] [cwd] -> "nudge" | "quiet" | the raw output
  local out
  out="$(jq -n --arg e "$1" --arg s "$2" --argjson a "${3:-false}" --arg c "${4:-$R}" \
    '{hook_event_name:$e, session_id:$s, stop_hook_active:$a, cwd:$c}' |
    bash "$KIT/hooks/nudge-ci.sh" 2>&1)"
  case "$out" in
  "") echo quiet ;;
  *'"additionalContext"'*) echo nudge ;;
  *) printf '%s\n' "$out" ;;
  esac
}

printf 'left over from before\n' >"$R/old-untracked.txt"
assert_eq "nudge-ci: SessionStart only records a baseline" "quiet" "$(nudge SessionStart s1)"
assert_eq "nudge-ci: a turn that changed nothing is quiet, even in a dirty tree" "quiet" "$(nudge Stop s1)"
printf 'two\n' >>"$R/a.txt"
assert_eq "nudge-ci: an edited file nudges" "nudge" "$(nudge Stop s1)"
assert_eq "nudge-ci: the same change nudges only once" "quiet" "$(nudge Stop s1)"
printf 'new\n' >"$R/sub/b.txt"
assert_eq "nudge-ci: a new untracked file nudges, from a subdirectory too" "nudge" "$(nudge Stop s1 false "$R/sub")"
git -C "$R" add -A
git -C "$R" commit -qm work
assert_eq "nudge-ci: committing already-nudged work is not a new change" "quiet" "$(nudge Stop s1)"
printf 'three\n' >>"$R/a.txt"
assert_eq "nudge-ci: never nudges inside a stop-hook continuation" "quiet" "$(nudge Stop s1 true)"
assert_eq "nudge-ci: changes made in that continuation are not nudged later" "quiet" "$(nudge Stop s1)"
nudge SessionStart s1 >/dev/null
printf 'four\n' >>"$R/a.txt"
nudge SessionStart s1 >/dev/null
assert_eq "nudge-ci: a compaction mid-turn does not reset the baseline" "nudge" "$(nudge Stop s1)"
# Settings installed before the SessionStart entry existed never record a baseline.
assert_eq "nudge-ci: no baseline + changes against HEAD nudges" "nudge" "$(nudge Stop s2)"
git -C "$R" add -A
git -C "$R" commit -qm more
assert_eq "nudge-ci: no baseline + clean tree is quiet" "quiet" "$(nudge Stop s3)"
mkdir -p "$TMP/plain"
assert_eq "nudge-ci: outside git it cannot tell, so it nudges" "nudge" "$(nudge Stop s4 false "$TMP/plain")"
# The fingerprint must not write blobs for uncommitted content into the user's repo.
printf 'uncommitted-content\n' >"$R/c.txt"
nudge Stop s1 >/dev/null
blob="$(git -C "$R" hash-object c.txt)"
leaked="no"
git -C "$R" cat-file -e "$blob" 2>/dev/null && leaked="yes"
assert_eq "nudge-ci: leaves no object behind in the repo" "no" "$leaked"
assert_eq "nudge-ci: leaves the index alone" "?? c.txt" "$(git -C "$R" status --porcelain)"

# --- the auditors accept one target ---------------------------------------------------------------
K="$TMP/kit"
mkdir -p "$K/scripts"
cp "$KIT/scripts/check-skills.sh" "$KIT/scripts/check-standards.sh" "$K/scripts/"
cp -R "$KIT/skills" "$KIT/standards" "$KIT/VERSION" "$K/"
git -C "$K" init -q
sed -i.bak 's/^license:.*//' "$K/skills/go-standards/SKILL.md" "$K/skills/zig-standards/SKILL.md"
out="$(bash "$K/scripts/check-skills.sh" go-standards 2>&1)"
assert_contains "check-skills <name>: reports that skill" "FAIL: go-standards:" "$out"
assert_eq "check-skills <name>: reads no other skill" "0" "$(grep -c zig-standards <<<"$out")"
assert_contains "check-skills <unknown name>: says so instead of examining nothing" "No such skill" \
  "$(bash "$K/scripts/check-skills.sh" no-such-skill 2>&1)"
printf '\n## 9 No period\n' | tee -a "$K/standards/languages/go.md" >>"$K/standards/languages/zig.md"
out="$(bash "$K/scripts/check-standards.sh" languages/go.md 2>&1)"
assert_contains "check-standards <doc>: reports that doc" "FAIL: languages/go.md:" "$out"
assert_eq "check-standards <doc>: reads no other doc" "0" "$(grep -c zig.md <<<"$out")"
assert_contains "check-standards <unknown doc>: says so instead of examining nothing" "No such standards doc" \
  "$(bash "$K/scripts/check-standards.sh" languages/nope.md 2>&1)"

audit() { jq -n --arg p "$1" '{tool_input:{file_path:$p}}' | bash "$KIT/hooks/audit-touched.sh" 2>&1; }
assert_contains "audit-touched: surfaces the edited skill's violation" "FAIL: go-standards:" "$(audit "$K/skills/go-standards/SKILL.md")"
assert_contains "audit-touched: surfaces the edited standard's violation" "FAIL: languages/go.md:" "$(audit "$K/standards/languages/go.md")"
assert_eq "audit-touched: quiet on a conforming skill" "" "$(audit "$K/skills/rust-standards/SKILL.md")"

# --- wiring -------------------------------------------------------------------------------------
S="$KIT/templates/claude-settings.json"
assert_eq "settings: nothing is injected on every prompt" "null" "$(jq -c '.hooks.UserPromptSubmit' "$S")"
assert_contains "settings: the hard rules still arrive at SessionStart" "mastergauge-context.sh" "$(jq -c '.hooks.SessionStart' "$S")"
assert_contains "settings: nudge-ci records its baseline at SessionStart" "nudge-ci.sh" "$(jq -c '.hooks.SessionStart' "$S")"

# The plugin wires the same hooks; only the command prefix may differ, or the two installs drift.
wiring() { jq -c '.hooks | map_values(map({matcher, hooks: (.hooks | map({s: (.command | capture("(?<n>[a-z-]+[.]sh)\"?$").n), timeout}))}))' "$1"; }
assert_eq "plugin hooks.json wires exactly what the settings template wires" "$(wiring "$S")" "$(wiring "$KIT/hooks/hooks.json")"
cmd="$(jq -r '.hooks.PreToolUse[] | select(.matcher == "Bash") | .hooks[0].command' "$KIT/hooks/hooks.json")"
FORCE_PUSH="git push --for""ce origin main"
plugin_guard() { # <project dir> -> what the plugin's Bash guard says about a bare force push
  jq -n --arg c "$FORCE_PUSH" '{tool_input:{command:$c}}' |
    CLAUDE_PROJECT_DIR="$1" CLAUDE_PLUGIN_ROOT="$KIT" sh -c "$cmd"
}
mkdir -p "$TMP/adopted repo"
: >"$TMP/adopted repo/.mastergauge.toml"
assert_contains "plugin guard denies in a repo that adopted mastergauge" '"deny"' "$(plugin_guard "$TMP/adopted repo")"
assert_eq "plugin guard stays out of any other repo" "" "$(plugin_guard "$TMP/plain")"
listed="$(jq -r '.agents[]' "$KIT/.claude-plugin/plugin.json" | sort)"
shipped="$(cd "$KIT" && find ./agents -name '*.md' ! -name README.md | sort)"
assert_eq "plugin.json lists every agent, and not agents/README.md" "$shipped" "$listed"
assert_eq "marketplace.json offers this repo as the plugin" "mastergauge ./" \
  "$(jq -r '.plugins[] | "\(.name) \(.source)"' "$KIT/.claude-plugin/marketplace.json")"

ts_report
