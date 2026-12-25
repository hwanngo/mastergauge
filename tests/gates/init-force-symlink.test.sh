#!/usr/bin/env bash
# Gate: scripts/init.sh must never write THROUGH a symlink. `CLAUDE.md -> AGENTS.md` is a common
# layout, and `--force` used to follow it: the generated CLAUDE.md stub landed in AGENTS.md, and a
# link pointing outside the repo had its target overwritten.
set -uo pipefail

DIR="$(cd -P "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091 # resolved relative to this file at runtime, same as every other test file
. "$DIR/../lib/assert.sh"
KIT="$(cd -P "$DIR/../.." && pwd)"
INIT="$KIT/scripts/init.sh"

TMP="$(mktemp -d 2>/dev/null || true)"
if [ -z "$TMP" ] || [ ! -d "$TMP" ]; then
  ts_skip "init-force-symlink" "mktemp -d failed"
  ts_report
  exit 0
fi
trap 'rm -rf "$TMP"' EXIT

kind() { if [ -L "$1" ]; then echo link; elif [ -f "$1" ]; then echo file; else echo none; fi; }

# --- CLAUDE.md -> AGENTS.md, with --force ---------------------------------------------------------
T="$TMP/inside"
mkdir -p "$T"
printf 'my rules\n' >"$T/AGENTS.md"
ln -s AGENTS.md "$T/CLAUDE.md"
rc=0
bash "$INIT" --target "$T" --force >/dev/null 2>&1 || rc=$?
assert_eq "link inside the repo: --force exits 0" "0" "$rc"
assert_contains "link inside the repo: AGENTS.md holds the kit's rules, not the stub" "## Hard rules" "$(cat "$T/AGENTS.md")"
assert_eq "link inside the repo: CLAUDE.md becomes a real file" "file" "$(kind "$T/CLAUDE.md")"

# --- links that leave the repo, with --force: one per writer --------------------------------------
T="$TMP/outside"
mkdir -p "$T/.claude/skills/mastergauge" "$TMP/shared"
for f in AGENTS.md CLAUDE.md justfile .mastergauge.toml .claude/skills/mastergauge/SKILL.md; do
  out="$TMP/shared/$(basename "$f")"
  printf 'keep me\n' >"$out"
  ln -s "$out" "$T/$f"
done
rc=0
bash "$INIT" --target "$T" --force --with-skills >/dev/null 2>&1 || rc=$?
assert_eq "links out of the repo: --force exits 0" "0" "$rc"
for f in AGENTS.md CLAUDE.md justfile .mastergauge.toml .claude/skills/mastergauge/SKILL.md; do
  assert_eq "links out of the repo: the file behind $f is untouched" "keep me" "$(cat "$TMP/shared/$(basename "$f")")"
  assert_eq "links out of the repo: $f becomes a real file" "file" "$(kind "$T/$f")"
done

# --- a dangling link counts as existing, so a plain run leaves it alone ---------------------------
T="$TMP/dangling"
mkdir -p "$T"
ln -s "$TMP/shared/not-there" "$T/justfile"
ln -s "$TMP/shared/not-there" "$T/CLAUDE.md"
bash "$INIT" --target "$T" >/dev/null 2>&1
assert_eq "dangling link: nothing is created behind it" "none" "$(kind "$TMP/shared/not-there")"
assert_eq "dangling link: the link itself stays" "link" "$(kind "$T/justfile")"

# --- a folder that links out of the repo ----------------------------------------------------------
T="$TMP/dirlink"
mkdir -p "$T" "$TMP/shared-github"
ln -s "$TMP/shared-github" "$T/.github"
rc=0
OUT="$(bash "$INIT" --target "$T" --force 2>&1)" || rc=$?
assert_eq "folder linked out of the repo: exits 0" "0" "$rc"
assert_eq "folder linked out of the repo: nothing written there" "" "$(find "$TMP/shared-github" -type f)"
assert_contains "folder linked out of the repo: says what was skipped" "skip   .github/CODEOWNERS (its folder links outside the repo)" "$OUT"

ts_report
