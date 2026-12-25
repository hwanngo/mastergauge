#!/usr/bin/env bash
# Gate: the kit's own gates must not pass because they skipped an input they could not read.
set -uo pipefail

DIR="$(cd -P "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091 # resolved relative to this file at runtime
. "$DIR/../lib/assert.sh"
# shellcheck disable=SC1091 # as above
. "$DIR/../lib/mastergauge.sh"
KIT="$(cd -P "$DIR/../.." && pwd)"
TMP="$(cd -P "$(mktemp -d)" && pwd)"
trap 'rm -rf "$TMP"' EXIT
build_mastergauge "gate-inputs" "$TMP/mastergauge"

# --- a misspelled severity -------------------------------------------------------------------------
mkdir -p "$TMP/ev/evals"
cp -R "$KIT/agents" "$TMP/ev/agents"
cp -R "$KIT/evals/cases" "$TMP/ev/evals/cases"
out="$(cd "$TMP/ev" && "$TMP/mastergauge" check-evals 2>&1)"
assert_eq "control: the shipped eval cases validate" "0" "$?"
key="$TMP/ev/evals/cases/stale-claims/answer-key.txt"
sed '1,/^required|/s/^required|/requried|/' "$key" >"$key.new" && mv "$key.new" "$key"
out="$(cd "$TMP/ev" && "$TMP/mastergauge" check-evals 2>&1)"
assert_eq "check-evals rejects an unknown severity" "1" "$?"
assert_contains "and quotes it" "requried" "$out"
printf 'src/a.py is broken: beta\n' >"$TMP/findings"
printf '# note\n\nrequried|src/a.py|alpha\nrequired|src/a.py|beta\n' >"$TMP/key"
out="$("$TMP/mastergauge" score-eval "$TMP/key" "$TMP/findings" 2>&1)"
assert_eq "score-eval refuses to score with one" "2" "$?"
printf '# note\n\nrequired|src/a.py|beta\n' >"$TMP/key"
out="$("$TMP/mastergauge" score-eval "$TMP/key" "$TMP/findings" 2>&1)"
assert_eq "control: comments and blank lines are fine" "0" "$?"

# --- a skill directory without SKILL.md ------------------------------------------------------------
mkdir -p "$TMP/sk/skills/orphan"
cp -R "$KIT/tests/fixtures/skills-known-good/." "$TMP/sk/"
echo x >"$TMP/sk/skills/orphan/skill.txt"
out="$(cd "$TMP/sk" && "$TMP/mastergauge" check-skills 2>&1)"
assert_eq "check-skills fails on a skill directory with no SKILL.md" "1" "$?"
assert_contains "and names it" "orphan" "$out"

# --- bump-version touches the frontmatter only -----------------------------------------------------
mkdir -p "$TMP/bv/scripts" "$TMP/bv/skills/a"
cp "$KIT/scripts/bump-version.sh" "$TMP/bv/scripts/"
echo 0.1.0 >"$TMP/bv/VERSION"
printf -- '---\nname: a\nmetadata:\n  version: 0.1.0\n---\n\nbody\n\n---\n\n  version: 3.9\n' >"$TMP/bv/skills/a/SKILL.md"
(cd "$TMP/bv" && bash scripts/bump-version.sh 0.3.0) >/dev/null 2>&1
assert_eq "a version in the body survives a bump" "  version: 0.3.0|  version: 3.9" \
  "$(grep version: "$TMP/bv/skills/a/SKILL.md" | paste -sd'|' -)"

# --- justfile --------------------------------------------------------------------------------------
if command -v just >/dev/null 2>&1; then
  dry="$(cd "$KIT" && just --dry-run eval some-case 2>&1)"
  assert_contains "just eval passes an empty findings path as its own argument" "--findings '' --confirm-model-call" "$dry"
  assert_contains "just gates checks catalog freshness, as CI does" "mastergauge skill-catalog" "$(cd "$KIT" && just --dry-run gates 2>&1)"
else
  ts_skip "justfile recipes" "just not available"
fi

ts_report
