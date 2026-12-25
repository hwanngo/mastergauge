#!/usr/bin/env bash
# SessionStart hook: inject the mastergauge hard rules into the agent's context
# (mirrors superpowers' SessionStart pattern). Fail-open: any problem → no output, exit 0.
# SessionStart fires again after a compaction, so the rules survive one without repeating on every prompt.
set -uo pipefail
command -v jq >/dev/null 2>&1 || exit 0

input="$(cat)"
event="$(printf '%s' "$input" | jq -r '.hook_event_name // "SessionStart"')"
cwd="$(printf '%s' "$input" | jq -r '.cwd // empty')"
[ -z "$cwd" ] && cwd="$PWD"

rules=""
# Prefer the "Hard rules" section of AGENTS.md; fall back to the mastergauge meta-skill.
if [ -f "$cwd/AGENTS.md" ]; then
  rules="$(awk '/^## /{ if (inblk) exit } /^## Hard rules/{ inblk=1 } inblk{ print }' "$cwd/AGENTS.md")"
fi
[ -z "$rules" ] && [ -f "$cwd/skills/mastergauge/SKILL.md" ] && rules="$(cat "$cwd/skills/mastergauge/SKILL.md")"
[ -z "$rules" ] && exit 0

# Layout-aware: in the kit the standards are at the root; in an adopting repo the kit is vendored
# (normally at .mastergauge/) and there is no root standards/. This one file is byte-copied to
# adopters and is checked by scripts/check-sync.sh, so it must serve both layouts with a runtime
# branch rather than forking into a second, adopter-flavoured copy that would drift.
sdir="standards/"
[ ! -d "$cwd/standards" ] && [ -d "$cwd/.mastergauge/standards" ] && sdir=".mastergauge/standards/"

banner="This repo follows mastergauge. Obey these hard rules from the first action; the full standards live in $sdir.

$rules"

jq -n --arg ev "$event" --arg ctx "$banner" \
  '{hookSpecificOutput: {hookEventName: $ev, additionalContext: ("<mastergauge-rules>\n" + $ctx + "\n</mastergauge-rules>")}}'
exit 0
