#!/usr/bin/env bash
# Gate: .mastergauge.toml is hand-edited, so every reader and writer of it has to cope with valid
# TOML it did not write itself, and must never discard what a person recorded there.
set -uo pipefail

DIR="$(cd -P "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091 # resolved relative to this file at runtime
. "$DIR/../lib/assert.sh"
KIT="$(cd -P "$DIR/../.." && pwd)"
VERSION="$(cat "$KIT/VERSION")"
TMP="$(cd -P "$(mktemp -d)" && pwd)"
trap 'rm -rf "$TMP"' EXIT

T="$TMP/repo"
M="$T/.mastergauge.toml"
mkdir "$T"
cp "$KIT/.editorconfig" "$T/.editorconfig" # one managed file, so check-sync has something to check
sync() {
  out="$(bash "$KIT/scripts/check-sync.sh" --target "$T" 2>&1)"
  rc=$?
}
init() { bash "$KIT/scripts/init.sh" --target "$T" "$@" 2>&1; }

printf 'version = "%s"\ndiverge = []\nwaivers = ["R1: reviewed"]\n' "$VERSION" >"$M"
sync
assert_eq "a one-line diverge list does not swallow waivers" "0" "$rc"

echo '# local' >>"$T/.editorconfig"
line="$(bash "$KIT/scripts/check-sync.sh" --target "$T" --print-diverge .editorconfig)"
printf 'version = "%s"\ndiverge = [\n  "%s",\n]\n' "$VERSION" "$line" >"$M"
sync
assert_eq "control: a declared divergence passes" "0" "$rc"
printf 'version = "%s"\ndiverge = [\n  # "%s",\n]\n' "$VERSION" "$line" >"$M"
sync
assert_eq "a commented-out declaration declares nothing" "1" "$rc"
cp "$KIT/.editorconfig" "$T/.editorconfig"

printf 'level = 0\n' >"$M"
sync
assert_eq "a marker without a version fails" "1" "$rc"
assert_contains "and says so" "no version" "$out"

printf 'version="0.0.1"\nlevel = 2\n' >"$M"
init >/dev/null
assert_contains "init refreshes a version written without spaces" "version = \"$VERSION\"" "$(cat "$M")"
printf 'level = 2\n' >"$M"
init >/dev/null
assert_contains "init adds a missing version" "version = \"$VERSION\"" "$(cat "$M")"
assert_contains "and keeps the rest" "level = 2" "$(cat "$M")"

printf 'version = "0.0.1"\nstacks = []\nlevel = 2\nwaivers = ["R1: reviewed"]\n' >"$M"
init --force >/dev/null
assert_contains "init --force keeps the claimed level" "level = 2" "$(cat "$M")"
assert_contains "and the waivers" "R1: reviewed" "$(cat "$M")"
assert_contains "while refreshing the version" "version = \"$VERSION\"" "$(cat "$M")"

printf 'see [x](standards/README.md)\n' >"$T/AGENTS.md"
sync
assert_contains "bad AGENTS.md links are reported" "AGENTS.md: links target" "$out"
case "$out" in *--force*) advice="--force" ;; *) advice="targeted" ;; esac
assert_eq "and the advice does not overwrite every placed file" "targeted" "$advice"

O="$TMP/owners"
mkdir "$O"
echo '* @real/team' >"$O/CODEOWNERS"
bash "$KIT/scripts/init.sh" --target "$O" >/dev/null 2>&1
placed="no"
[ -e "$O/.github/CODEOWNERS" ] && placed="yes"
assert_eq "init does not shadow an existing CODEOWNERS with the placeholder" "no" "$placed"

ts_report
