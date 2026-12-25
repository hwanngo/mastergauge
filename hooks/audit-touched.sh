#!/usr/bin/env bash
# PostToolUse(Write|Edit|MultiEdit): when an agent edits a skills/*/SKILL.md or a
# standards/<domain>/*.md, run the matching mastergauge auditor and surface any violations right away —
# the gap a commit-time gate can't cover, since an agent can write a malformed instruction file long
# before a commit. Warn-only, fail-open: a missing auditor, jq, or any error lets the action proceed.
# Only the edited file is audited; the full sweep is `just gates`, and takes seconds per run.
# See hooks/README.md.
set -uo pipefail
command -v jq >/dev/null 2>&1 || exit 0

path="$(cat | jq -r '.tool_input.file_path // empty')"
[ -n "$path" ] && [ -f "$path" ] || exit 0

root="$(git -C "$(dirname "$path")" rev-parse --show-toplevel 2>/dev/null)" || exit 0
[ -n "$root" ] || exit 0
# Match on the path inside the repo: an absolute path can hold an earlier "standards/" of its own.
path="$(cd -P "$(dirname "$path")" && pwd -P)/$(basename "$path")"
path="${path#"$(cd -P "$root" && pwd -P)"/}"
# The auditors are commands of the kit's own Go module, so only the kit's repo (or a fork) has them.
grep -qx 'module github.com/hwanngo/mastergauge' "$root/go.mod" 2>/dev/null || exit 0
command -v go >/dev/null 2>&1 || exit 0

case "$path" in
skills/*/SKILL.md)
  check="check-skills"
  name="$(basename "$(dirname "$path")")"
  ;;
standards/*/README.md) exit 0 ;;
standards/*/*.md)
  check="check-standards"
  name="${path#standards/}"
  ;;
*) exit 0 ;;
esac
warn="$(cd "$root" && go run ./cmd/mastergauge "$check" "$name" 2>&1 | grep "^FAIL: $name:")" || true

[ -n "$warn" ] || exit 0
jq -n --arg w "$warn" '{hookSpecificOutput: {hookEventName: "PostToolUse", additionalContext: ("mastergauge audit — the instruction file you just edited has template/spec violations:\n" + $w + "\nFix them so the skill/standard stays conformant (`mastergauge check-skills`, `mastergauge check-standards`).")}}'
exit 0
