#!/usr/bin/env bash
# Gate: the kit's own gates must not pass because they skipped an input they could not read.
set -uo pipefail

DIR="$(cd -P "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091 # resolved relative to this file at runtime
. "$DIR/../lib/assert.sh"
KIT="$(cd -P "$DIR/../.." && pwd)"
TMP="$(cd -P "$(mktemp -d)" && pwd)"
trap 'rm -rf "$TMP"' EXIT

# --- a misspelled severity -------------------------------------------------------------------------
mkdir -p "$TMP/ev/scripts" "$TMP/ev/evals"
cp "$KIT/scripts/check-evals.sh" "$TMP/ev/scripts/"
cp -R "$KIT/agents" "$TMP/ev/agents"
cp -R "$KIT/evals/cases" "$TMP/ev/evals/cases"
out="$(bash "$TMP/ev/scripts/check-evals.sh" 2>&1)"
assert_eq "control: the shipped eval cases validate" "0" "$?"
key="$TMP/ev/evals/cases/stale-claims/answer-key.txt"
sed '1,/^required|/s/^required|/requried|/' "$key" >"$key.new" && mv "$key.new" "$key"
out="$(bash "$TMP/ev/scripts/check-evals.sh" 2>&1)"
assert_eq "check-evals rejects an unknown severity" "1" "$?"
assert_contains "and quotes it" "requried" "$out"
printf 'src/a.py is broken: beta\n' >"$TMP/findings"
printf '# note\n\nrequried|src/a.py|alpha\nrequired|src/a.py|beta\n' >"$TMP/key"
out="$(bash "$KIT/scripts/score-eval.sh" "$TMP/key" "$TMP/findings" 2>&1)"
assert_eq "score-eval refuses to score with one" "2" "$?"
printf '# note\n\nrequired|src/a.py|beta\n' >"$TMP/key"
out="$(bash "$KIT/scripts/score-eval.sh" "$TMP/key" "$TMP/findings" 2>&1)"
assert_eq "control: comments and blank lines are fine" "0" "$?"

# --- a skill directory without SKILL.md ------------------------------------------------------------
mkdir -p "$TMP/sk/scripts" "$TMP/sk/skills/orphan"
cp "$KIT/scripts/check-skills.sh" "$TMP/sk/scripts/"
cp -R "$KIT/tests/fixtures/skills-known-good/." "$TMP/sk/"
echo x >"$TMP/sk/skills/orphan/skill.txt"
out="$(bash "$TMP/sk/scripts/check-skills.sh" 2>&1)"
assert_eq "check-skills fails on a skill directory with no SKILL.md" "1" "$?"
assert_contains "and names it" "orphan" "$out"

# --- GitHub heading anchors ------------------------------------------------------------------------
links() { # links <markdown> — run check-links on a tree holding it as README.md; prints the status
  rm -rf "$TMP/li"
  mkdir -p "$TMP/li/scripts"
  cp "$KIT/scripts/check-links.sh" "$TMP/li/scripts/"
  printf 'x\n' >"$TMP/li/my file.md"
  printf '%b' "$1" >"$TMP/li/README.md"
  bash "$TMP/li/scripts/check-links.sh" >/dev/null 2>&1
  echo "$?"
}
assert_eq "a dropped character leaves both its spaces" "0" "$(links '# A\n\n## Build & deploy\n\n[x](#build--deploy)\n')"
assert_eq "so the collapsed form is broken" "1" "$(links '# A\n\n## Build & deploy\n\n[x](#build-deploy)\n')"
assert_eq "an em dash is dropped the same way" "0" "$(links '# A\n\n## Setup — local\n\n[x](#setup--local)\n')"
assert_eq "accented letters stay" "0" "$(links '# A\n\n## Café Écrit\n\n[x](#café-écrit)\n')"
assert_eq "and may be percent-encoded in the link" "0" "$(links '# A\n\n## Café\n\n[x](#caf%C3%A9)\n')"
# shellcheck disable=SC2016 # Markdown backquotes
assert_eq "code in a heading keeps its text" "0" "$(links '# A\n\n## Use `net/http` now\n\n[x](#use-nethttp-now)\n')"
assert_eq "a link in a heading keeps only its text" "0" "$(links '# A\n\n## See [docs](README.md)\n\n[x](#see-docs)\n')"
assert_eq "a percent-encoded file name resolves" "0" "$(links '# A\n\n[x](my%20file.md)\n')"
assert_eq "control: a missing one does not" "1" "$(links '# A\n\n[x](no%20file.md)\n')"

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
  assert_contains "just gates checks catalog freshness, as CI does" "gen-skill-catalog.sh" "$(cd "$KIT" && just --dry-run gates 2>&1)"
else
  ts_skip "justfile recipes" "just not available"
fi

ts_report
