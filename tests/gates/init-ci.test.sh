#!/usr/bin/env bash
# Gate: init writes a CI workflow for the project at hand. It used to copy the template with a job for
# every stack, on uv and pnpm, so CI was red until somebody had edited it. init-go.test.sh holds the Go
# version to the same output.
set -uo pipefail

DIR="$(cd -P "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091 # resolved relative to this file at runtime, same as every other test file
. "$DIR/../lib/assert.sh"
KIT="$(cd -P "$DIR/../.." && pwd)"
TMP="$(cd -P "$(mktemp -d)" && pwd)"
trap 'rm -rf "$TMP"' EXIT
WF=.github/workflows/ci.yml

init() { bash "$KIT/scripts/init.sh" --target "$@" 2>&1; }
jobs_of() { sed -n '/^jobs:/,$p' "$1/$WF" | sed -nE 's/^  ([a-z-]+):$/\1/p' | paste -sd' ' -; }
# job <repo> <name> — that job's lines
job() { awk -v j="  $2:" '/^  [^ ]/ { on = ($0 == j) } on' "$1/$WF"; }

R="$TMP/mixed"
mkdir -p "$R/web" "$R/admin" "$R/api"
echo '{}' | tee "$R/web/package.json" >"$R/admin/package.json"
touch "$R/web/package-lock.json" "$R/api/pyproject.toml" "$R/api/poetry.lock"
log="$(init "$R")"
assert_eq "only the jobs the project needs, one for each package manager" \
  "mastergauge-sync python node-pnpm node-npm ci-required" "$(jobs_of "$R")"
assert_contains "init says which" "$WF (jobs: python node-pnpm node-npm)" "$log"
assert_contains "the required check waits for them all" "needs: [mastergauge-sync, python, node-pnpm, node-npm]" "$(job "$R" ci-required)"
assert_contains "each runs in its own folder" "dir: [web]" "$(job "$R" node-npm)"
assert_contains "npm installs from its lockfile" "run: npm ci" "$(job "$R" node-npm)"
assert_eq "and pnpm stays out of it" "" "$(job "$R" node-npm | grep pnpm)"
assert_contains "Poetry runs the gates" "run: poetry run pyright" "$(job "$R" python)"
assert_eq "and uv stays out of it" "" "$(job "$R" python | grep -w uv)"
assert_eq "every checkout fetches the kit" "$(grep -c 'actions/checkout@' "$R/$WF")" "$(grep -c 'false, submodules: true }' "$R/$WF")"

# Each manager's job runs what `just ci` runs.
while IFS='|' read -r lock manifest install runner; do
  rm -rf "$TMP/one"
  mkdir "$TMP/one"
  echo '{}' >"$TMP/one/$manifest"
  touch "$TMP/one/$lock"
  init "$TMP/one" >/dev/null
  text="$(cat "$TMP/one/$WF")"
  assert_contains "$lock: installs from the lockfile" "$install" "$text"
  if [ "$manifest" = package.json ]; then
    gates="biome ci|typecheck|test|build"
  else
    gates="ruff check|ruff format|pyright|pytest"
  fi
  ran="$(grep -E "run: $runner ($gates)" <<<"$text" | grep -oE "($gates)" | LC_ALL=C sort -u | grep -c .)"
  assert_eq "$lock: runs the four gates" 4 "$ran"
done <<'E'
pnpm-lock.yaml|package.json|pnpm install --frozen-lockfile|pnpm
package-lock.json|package.json|npm ci|npm (exec --no --|run)
yarn.lock|package.json|yarn install --immutable|yarn run
bun.lock|package.json|bun install --frozen-lockfile|bun run
uv.lock|pyproject.toml|uv sync --locked|uv run( --with pyright)?
poetry.lock|pyproject.toml|poetry check --lock|poetry run
pdm.lock|pyproject.toml|pdm install --frozen-lockfile|pdm run
Pipfile.lock|pyproject.toml|pipenv sync --dev|pipenv run
requirements.txt|pyproject.toml|pip install -r requirements.txt|.venv/bin/python -m
E

# Pinning the actions, as init says to, made the workflow differ from the kit, and the drift gate that
# runs in it failed.
sync() { bash "$KIT/scripts/check-sync.sh" --target "$R" 2>&1; }
assert_contains "an action on a tag: the drift gate asks for pinact" "$WF has actions on a tag" "$(sync)"
sed -i.bak -E 's/(uses: [^@ ]+)@[^ ]+( #.*)?$/\1@1111111111111111111111111111111111111111 # v1.2.3/' "$R/$WF"
assert_contains "pinned: it passes" "= $WF (declared divergence: written by init" "$(sync)"
sed -i.bak 's/npm run test/true/' "$R/$WF"
assert_contains "a gate taken out is still reported" "! $WF declared divergence but content changed" "$(sync)"

before="$(cksum <"$R/$WF")"
assert_contains "a workflow that is there is kept" "skip   $WF (exists)" "$(init "$R")"
assert_eq "as it was" "$before" "$(cksum <"$R/$WF")"
touch "$R/go.mod"
assert_contains "a stack added later is brought up" "$WF has no go job" "$(init "$R")"

mkdir "$TMP/none"
init "$TMP/none" >/dev/null
assert_eq "no stack yet: every job, to choose from" "mastergauge-sync python node go rust ci-required" "$(jobs_of "$TMP/none")"

if command -v actionlint >/dev/null 2>&1; then
  for f in "$R" "$TMP/one" "$TMP/none"; do
    assert_eq "actionlint accepts ${f##*/}" "" "$(actionlint -shellcheck= "$f/$WF" 2>&1)"
  done
else
  ts_skip "actionlint on what init writes" "actionlint not installed"
fi

ts_report
