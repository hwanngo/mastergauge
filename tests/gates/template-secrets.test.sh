#!/usr/bin/env bash
# Gate: two templates whose security lines looked right and did nothing.
#   dockerignore — a pattern without `**/` matches only at the context root, so apps/api/.env shipped.
#   ci.yml       — bare `uvx pip-audit` audits uvx's own empty environment and always reports clean.
set -uo pipefail

DIR="$(cd -P "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091 # resolved relative to this file at runtime, same as every other test file
. "$DIR/../lib/assert.sh"
KIT="$(cd -P "$DIR/../.." && pwd)"

IGNORE="$(cat "$KIT/templates/dockerignore")"
for p in '**/.env' '**/.env.*' '**/*.pem' '**/*.key' '**/.npmrc' '**/.aws' '**/secrets'; do
  hit=no
  if grep -qxF -- "$p" <<<"$IGNORE"; then hit=yes; fi
  assert_eq "dockerignore: $p is ignored at every depth" "yes" "$hit"
done
# Last match wins, so the exception has to come after the pattern it excepts.
assert_eq "dockerignore: .env.example is re-included after .env.*" '!**/.env.example' \
  "$(grep -E '\.env\.' <<<"$IGNORE" | tail -1)"

AUDITS="$(grep -E '^[^#]*pip-audit' "$KIT/templates/github/workflows/ci.yml")"
assert_contains "ci.yml: pip-audit reads the exported lockfile" "-r " "$AUDITS"

ts_report
