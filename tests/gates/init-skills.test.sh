#!/usr/bin/env bash
# init.sh --with-skills installs a base set plus what the repo's manifests ask for, with every
# standards/ path rewritten to the vendored kit. Asserts on the INSTALLED files, never the source.
set -uo pipefail

DIR="$(cd -P "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091 # resolved relative to this file at runtime, same as every other test file
. "$DIR/../lib/assert.sh"
ROOT="$(cd -P "$DIR/../.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

new_repo() { # <name> — a repo with the working-tree kit vendored at .mastergauge
  mkdir -p "$TMP/$1/.mastergauge"
  (cd "$ROOT" && tar -cf - VERSION AGENTS.md .editorconfig .gitattributes templates hooks scripts standards skills) |
    (cd "$TMP/$1/.mastergauge" && tar -xf -)
}
init() { bash "$TMP/$1/.mastergauge/scripts/init.sh" --target "$TMP/$1" "${@:2}" 2>&1; }
skills_in() { (cd "$TMP/$1/.claude/skills" 2>/dev/null && find . -name SKILL.md | sed 's#^\./##; s#/SKILL.md##; s#-standards$##' | LC_ALL=C sort | xargs); }
BASE="ci-cd code-quality git-workflow mastergauge security testing-strategy"

new_repo empty
init empty >/dev/null
assert_eq "without the flag no skill is installed" "" "$(skills_in empty)"
init empty --with-skills --dry-run >/dev/null
assert_eq "--dry-run writes no skill" "" "$(skills_in empty)"
out="$(init empty --with-skills --with-hooks)"
assert_eq "no stack: the base set only (the installed hooks do not count as a shell project)" "$BASE" "$(skills_in empty)"
assert_contains "the install is reported" "place  .claude/skills/mastergauge/SKILL.md" "$out"

new_repo web
mkdir -p "$TMP/web/apps/api" "$TMP/web/node_modules/x"
printf '{"dependencies":{"react":"1","next":"1"}}\n' >"$TMP/web/package.json"
printf '[project]\ndependencies = ["fastapi>=0.1", "django-stubs"]\n' >"$TMP/web/apps/api/pyproject.toml"
printf 'module x\n' >"$TMP/web/node_modules/x/go.mod"
init web --with-skills --skill caching-standards >/dev/null
assert_eq "monorepo: detected stacks, nested ones included, plus --skill" \
  "accessibility caching ci-cd code-quality fastapi git-workflow mastergauge next python react security testing-strategy typescript" "$(skills_in web)"
printf 'mine\n' >"$TMP/web/.claude/skills/react-standards/SKILL.md"
init web --with-skills >/dev/null
assert_eq "a re-run keeps an edited skill" "mine" "$(cat "$TMP/web/.claude/skills/react-standards/SKILL.md")"

new_repo bad
rc=0
init bad --skill no-such >/dev/null || rc=$?
assert_eq "an unknown --skill is refused" "2" "$rc"

# Every skill the kit ships, so a new path spelling cannot slip through unrewritten.
new_repo all
args=()
for d in "$ROOT"/skills/*/; do args+=(--skill "$(basename "$d")"); done
init all "${args[@]}" >/dev/null
cd "$TMP/all" || exit 1
assert_eq "all skills installed" "$(find "$ROOT/skills" -name SKILL.md | wc -l | tr -d ' ')" \
  "$(find .claude/skills -name SKILL.md | wc -l | tr -d ' ')"
assert_eq "no kit-relative standards/ path survives" "" \
  "$(grep -rhoE '(^|[^A-Za-z0-9/_-])(\.\./\.\./)?standards/[A-Za-z]*' .claude/skills | sort -u)"
dead=""
links=0
for f in .claude/skills/*/SKILL.md; do
  while IFS= read -r p; do
    [ -n "$p" ] || continue
    links=$((links + 1))
    [ -e "$(dirname "$f")/$p" ] || dead="$dead $f:$p"
  done <<<"$(grep -oE '\]\([^):]*\.md' "$f" | sed 's/^](//')"
  while IFS= read -r p; do
    [ -n "$p" ] || continue
    links=$((links + 1))
    [ -e "$p" ] || dead="$dead $f:$p"
  done <<<"$(grep -oE '(^|[^/])\.mastergauge/standards/[A-Za-z0-9/_-]+\.md' "$f" | sed 's/^[^.]*//')"
done
assert_eq "every rewritten link and path opens a file in the adopter" "" "$dead"
assert_eq "…and there were paths to check" "yes" "$([ "$links" -ge 100 ] && echo yes || echo "no ($links)")"
assert_contains "names that merely end in standards/ are left alone" "golang-standards/project-layout" \
  "$(cat .claude/skills/go-standards/SKILL.md)"

ts_report
