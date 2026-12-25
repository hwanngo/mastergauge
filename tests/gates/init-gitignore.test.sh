#!/usr/bin/env bash
# Gate: a repo that adopts the kit does not commit its secrets, and does commit the files the kit placed.
# init placed no .gitignore at all, while the kit's own L1 checklist asks for one that covers secrets.
# init-go.test.sh holds the Go version to what is asserted here on init.sh.
set -uo pipefail

DIR="$(cd -P "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091 # resolved relative to this file at runtime, same as every other test file
. "$DIR/../lib/assert.sh"
KIT="$(cd -P "$DIR/../.." && pwd)"
TMP="$(cd -P "$(mktemp -d)" && pwd)"
trap 'rm -rf "$TMP"' EXIT

# A developer who ignores .claude/ and .cursor/ in every repo must still see the shared files in them.
printf '.claude/\n.cursor/\n' >"$TMP/global"
export GIT_CONFIG_GLOBAL="$TMP/gitconfig" GIT_CONFIG_NOSYSTEM=1
git config --global core.excludesFile "$TMP/global"

# ignored <repo> — of the names on stdin, those git ignores
ignored() { git -C "$1" check-ignore --no-index --stdin; }
newrepo() { git init -q "$1"; }
init() { bash "$KIT/scripts/init.sh" --target "$@" 2>&1; }

newrepo "$TMP/new"
echo '{}' >"$TMP/new/package.json"
log="$(init "$TMP/new" --with-hooks --skill go-standards)"
assert_contains "a repo without one gets a .gitignore" "place  .gitignore" "$log"

private='.env
.env.production
.env-staging
api/.env.local
prod.env
node_modules/x/index.js
.venv/bin/python
web/dist/app.js
app/__pycache__/a.pyc
.claude/settings.local.json
.claude/worktrees/x
.cursor/state
.aider.chat.history.md'
assert_eq "secrets, build output and assistant scratch are ignored" "$private" "$(ignored "$TMP/new" <<<"$private")"
assert_eq "env templates and lockfiles are not" "" "$(printf '%s\n' .env.example api/.env.sample .env.template .env.example.md \
  uv.lock pnpm-lock.yaml go.sum src/env.ts | ignored "$TMP/new")"

placed="$(cd "$TMP/new" && find . -type f -not -path './.git/*' -not -path './.claude/hooks/bin/*' | sed 's#^\./##')"
assert_contains "control: the hooks and skills are among the placed files" ".claude/skills/go-standards/SKILL.md" "$placed"
assert_eq "no file the kit placed is ignored" "" "$(ignored "$TMP/new" <<<"$placed")"

# --- a repo that has one: it is the team's, not a copy of the kit's ---------------------------------
newrepo "$TMP/own"
echo '*.log' >"$TMP/own/.gitignore"
log="$(init "$TMP/own" --force)"
assert_eq "an existing .gitignore is kept, --force or not" "*.log" "$(cat "$TMP/own/.gitignore")"
assert_contains "and it is said that .env would be committed" "note   .gitignore does not cover .env" "$log"
echo '.env' >>"$TMP/own/.gitignore"
assert_eq "nothing is said once it is covered" "" "$(init "$TMP/own" | grep "does not cover")"

# --- what the Node gates need -----------------------------------------------------------------------
assert_contains "Biome missing: how to add it" "pnpm add -D -E @biomejs/biome" "$(init "$TMP/new")"
assert_contains "the scripts the gates run are named" "package.json: the gates need these scripts: typecheck test build" "$(init "$TMP/new")"
echo '{"scripts": {"test": "x", "build" : "x"}, "devDependencies": {"@biomejs/biome": "2"}}' >"$TMP/new/package.json"
log="$(init "$TMP/new")"
assert_eq "Biome present: nothing to add" "" "$(grep "pnpm add" <<<"$log")"
assert_contains "only the missing script is named" "package.json: the gates need these scripts: typecheck
" "$log
"

ts_report
