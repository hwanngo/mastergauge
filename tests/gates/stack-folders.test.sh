#!/usr/bin/env bash
# Gate: a stack that lives in a subfolder (web/package.json, api/pyproject.toml) is found by init.sh and
# run by the justfile. Both looked at the repo's root only, so `just ci` passed such a repo without
# having run anything. init-go.test.sh holds the Go version to what is asserted here on init.sh.
set -uo pipefail

DIR="$(cd -P "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091 # resolved relative to this file at runtime, same as every other test file
. "$DIR/../lib/assert.sh"
KIT="$(cd -P "$DIR/../.." && pwd)"
TMP="$(cd -P "$(mktemp -d)" && pwd)"
trap 'rm -rf "$TMP"' EXIT

init() { bash "$KIT/scripts/init.sh" --target "$1" 2>&1; }

# The last line of folders are not the repo's own projects: installed, generated, or test data.
R="$TMP/nested repo"
mkdir -p "$R/api/tools" "$R/web/packages/ui" "$R/web admin" "$R/svc/a" "$R/svc/b" \
  "$R/node_modules/x" "$R/.mastergauge/x" "$R/tests/fixtures/x" "$R/svc/a/testdata" "$R/dist"
for d in web web/packages/ui 'web admin' node_modules/x .mastergauge/x tests/fixtures/x dist; do echo '{}' >"$R/$d/package.json"; done
touch "$R/api/pyproject.toml" "$R/api/tools/pyproject.toml" "$R/svc/a/go.mod" "$R/svc/b/go.mod" "$R/svc/a/testdata/go.mod" "$R/api/Dockerfile"
log="$(init "$R")"

assert_contains "every stack is detected" "Detected stacks: python node go docker" "$log"
for f in biome.json .nvmrc .golangci.yml .dockerignore api/.python-version; do
  assert_eq "$f is placed" yes "$([ -f "$R/$f" ] && echo yes)"
done
assert_eq "uv reads no .python-version above the project, so none is put there" no "$([ -e "$R/.python-version" ] && echo yes || echo no)"
assert_contains "the snippet goes in the project's own file" "into api/pyproject.toml" "$log"
assert_contains "what package.json lacks names the file" "web/package.json: the lint gate needs Biome" "$log"
assert_contains "the CI job runs in the folders" "dir: [svc/a, svc/b]" "$(cat "$R/.github/workflows/ci.yml")"
assert_contains "Dependabot is left to do by hand" "the go job in .github/dependabot.yml: [svc/a, svc/b]" "$log"
assert_contains "a build in the subfolder needs its own .dockerignore" "copy .dockerignore to api/" "$log"

assert_eq "nothing is said once CI has it" "" "$(init "$R" | grep 'the go job')"
sed -i.bak 's#dir: \[svc/a, svc/b\]#dir: [svc/a]#' "$R/.github/workflows/ci.yml"
assert_contains "a folder that CI lacks is named" "set dir: [svc/a, svc/b] for the go job in .github/workflows/ci.yml" "$(init "$R")"

mkdir "$TMP/root"
echo '{}' >"$TMP/root/package.json"
log="$(init "$TMP/root")"
assert_eq "a manifest at the root asks for no change to CI" "" "$(grep 'dir: ' <<<"$log")"

# --- versions ---------------------------------------------------------------------------------------
# The pins name the latest Node and Python. In a project that a team already runs, placing them changed
# the version it runs on.
V="$TMP/versions"
mkdir -p "$V/web" "$V/api"
echo '{}' >"$V/web/package.json"
touch "$V/web/package-lock.json" "$V/api/pyproject.toml" "$V/api/poetry.lock"
log="$(init "$V")"
assert_eq "an existing project gets no version it did not choose" "" "$(cd "$V" && find . -name .nvmrc -o -name .python-version)"
assert_contains "it is asked for its own Node" ".nvmrc: not placed, since web/package-lock.json shows an existing project" "$log"
assert_contains "and its own Python" "api/.python-version: not placed, since api/poetry.lock shows an existing project" "$log"
echo 20 >"$V/.nvmrc"
echo 3.11 >"$V/api/.python-version"
bash "$KIT/scripts/init.sh" --target "$V" --force >/dev/null 2>&1
assert_eq "--force leaves the versions it has" "20 3.11" "$(cat "$V/.nvmrc" "$V/api/.python-version" | paste -sd' ' -)"

# --- the CI template ------------------------------------------------------------------------------
for job in python node go rust; do
  # shellcheck disable=SC2016 # a GitHub expression
  assert_eq "ci.yml: the $job job runs in its dir" "1 1" "$(awk -v j="  $job:" '
    /^  [a-z-]+:$/ { on = ($0 == j) }
    on && /dir: \[\.\]/ { d++ }
    on && /working-directory: \$\{\{ matrix\.dir \}\}$/ && !w { w++ }
    END { print d + 0, w + 0 }' "$KIT/templates/github/workflows/ci.yml")"
done

# `just ci` passed code with type errors, which CI then failed. And `uvx pyright` runs outside the
# project's environment, so there it could not resolve any import of a dependency.
ci_yml="$(cat "$KIT/templates/github/workflows/ci.yml")"
assert_contains "ci.yml: pyright sees the project's dependencies" "- run: uv run --with pyright pyright" "$ci_yml"
assert_contains "ci.yml: Node is type-checked" "- run: pnpm typecheck" "$ci_yml"
assert_contains "ci.yml: Go is scanned for known vulnerabilities" "govulncheck ./..." "$ci_yml"
assert_eq "ci.yml: setup-go forbids a newer Go, which building a tool at @latest can need" "" \
  "$(grep 'go install .*@latest' <<<"$ci_yml" | grep -v 'GOTOOLCHAIN=auto')"

# --- the justfile, with tools that only say where they ran ------------------------------------------
if ! command -v just >/dev/null 2>&1; then
  ts_skip "the justfile runs every folder" "just not available"
  ts_report
  exit 0
fi
mkdir "$TMP/bin"
for t in uv pnpm npm yarn bun poetry pdm pipenv python3 go golangci-lint gofumpt cargo pre-commit; do
  # shellcheck disable=SC2016 # expands when the stub runs
  printf '#!/bin/sh\necho "RAN ${PWD#"$REPO"} %s $*"\ncase "$FAIL" in "") exit 0 ;; esac\ncase "%s $*" in "$FAIL"*) exit 1 ;; esac\n' "$t" "$t" >"$TMP/bin/$t"
done
chmod +x "$TMP/bin/"*
export PATH="$TMP/bin:$PATH" FAIL=
# ran <repo> <recipe> — the commands it ran, each after the folder it ran in
ran() { (cd "$1" && REPO="$1" just "$2" 2>&1 | sed -n 's/^RAN //p'); }

assert_eq "test runs in every folder" "/api uv run pytest -q --ignore=.mastergauge
/web admin pnpm test
/web pnpm test
/svc/a go test -race ./...
/svc/b go test -race ./..." "$(ran "$R" test)"
assert_eq "so does build" "/web admin pnpm build
/web pnpm build
/svc/a go build ./...
/svc/b go build ./..." "$(ran "$R" build)"
assert_eq "so does lint" "/api uv run ruff check . --extend-exclude .mastergauge
/api uv run ruff format --check . --extend-exclude .mastergauge
/api uv run --with pyright pyright
/web admin pnpm biome ci .
/web admin pnpm typecheck
/web pnpm biome ci .
/web pnpm typecheck
/svc/a golangci-lint run
/svc/b golangci-lint run" "$(ran "$R" lint)"
assert_contains "so does setup" "/web pnpm install" "$(ran "$R" setup)"
assert_contains "so does fmt" "/web pnpm biome format --write ." "$(ran "$R" fmt)"
assert_eq "a manifest at the root runs at the root, and only there" " pnpm test" "$(
  mkdir -p "$TMP/root/web"
  echo '{}' >"$TMP/root/web/package.json"
  ran "$TMP/root" test
)"
# --- a project below another ------------------------------------------------------------------------
B="$TMP/below"
mkdir -p "$B/web" "$B/packages/ui" "$B/tools" "$B/bin/cli" "$B/jobs" "$B/fuzz" "$B/crates/a"
echo '{}' | tee "$B/package.json" "$B/web/package.json" >"$B/packages/ui/package.json"
touch "$B/web/pnpm-lock.yaml" "$B/go.mod" "$B/tools/go.mod" "$B/bin/go.mod" "$B/bin/cli/main.go" \
  "$B/pyproject.toml" "$B/jobs/pyproject.toml" "$B/jobs/uv.lock" "$B/Cargo.toml" "$B/fuzz/Cargo.toml" "$B/fuzz/Cargo.lock" "$B/crates/a/Cargo.toml"
log="$(init "$B")"
assert_eq "one with its own lockfile, or a Go module with code, runs by itself; a workspace member does not" " uv run pytest -q --ignore=.mastergauge
/jobs uv run pytest -q --ignore=.mastergauge
 pnpm test
/web pnpm test
 go test -race ./...
/bin go test -race ./...
 cargo test --workspace --all-features
/fuzz cargo test --workspace --all-features" "$(ran "$B" test)"
for want in "the python job in .github/dependabot.yml: [., jobs]" "the node job in .github/dependabot.yml: [., web]" \
  "the go job in .github/dependabot.yml: [., bin]" "the rust job in .github/dependabot.yml: [., fuzz]"; do
  assert_contains "init names it: $want" "$want" "$log"
done

# --- a project's own package manager ---------------------------------------------------------------------
# The gates ran uv and pnpm whatever the project used. In a team's npm or Poetry project that made a
# second environment and lockfile, or failed.
M="$TMP/managers"
manager() { # <lockfile> <manifest> <recipe> — what runs in a project with that lockfile
  rm -rf "$M"
  mkdir -p "$M/app"
  echo '{}' >"$M/app/$2"
  touch "$M/app/$1"
  init "$M" >"$TMP/managers.log"
  ran "$M" "$3"
}
js_ran() { printf '/app %s biome ci .\n/app %s typecheck\n/app %s test\n/app %s build' "$1" "$2" "$2" "$2"; }
py_ran() {
  printf '/app %s ruff check . --extend-exclude .mastergauge\n/app %s ruff format --check . --extend-exclude .mastergauge\n' "$1" "$1"
  printf '/app %s pyright\n/app %s pytest -q --ignore=.mastergauge' "$2" "$1"
}
while IFS='|' read -r lock bin run add; do
  assert_eq "$lock: the gates run on it" "$(js_ran "$bin" "$run")" "$(manager "$lock" package.json ci)"
  assert_contains "$lock: and Biome is added with it" "$add @biomejs/biome" "$(cat "$TMP/managers.log")"
done <<'E'
pnpm-lock.yaml|pnpm|pnpm|pnpm add -D -E
package-lock.json|npm exec --no --|npm run|npm install -D -E
yarn.lock|yarn run|yarn run|yarn add -D -E
bun.lock|bun run|bun run|bun add -d -E
E
assert_eq "pnpm is what a new project gets, so nothing is said" "" "$(manager pnpm-lock.yaml package.json ci >/dev/null && grep keeps "$TMP/managers.log")"
while IFS='|' read -r lock py types; do
  assert_eq "$lock: the gates run on it" "$(py_ran "$py" "$types")" "$(manager "$lock" pyproject.toml ci)"
done <<'E'
uv.lock|uv run|uv run --with pyright
poetry.lock|poetry run|poetry run
pdm.lock|pdm run|pdm run
Pipfile.lock|pipenv run|pipenv run
requirements.txt|python3 -m|python3 -m
E
assert_contains "init says pip stays, and tells of uv" "app/requirements.txt: this project keeps pip" "$(cat "$TMP/managers.log")"
assert_contains "and where to read why" "Why a new project gets uv, and how to move: standards/practices/dependencies.md" "$(cat "$TMP/managers.log")"
mkdir -p "$M/app/.venv/bin"
cp "$TMP/bin/python3" "$M/app/.venv/bin/python"
assert_contains "pip in a .venv: pyright is pointed at it, or it resolves no import" \
  "python3 -m pyright --pythonpath .venv/bin/python" "$(ran "$M" lint)"
assert_eq "setup installs with it" "/app poetry install" "$(manager poetry.lock pyproject.toml setup | grep app)"

for pair in "test:pnpm test" "build:go build" "lint:golangci-lint run" "lint:uv run --with pyright pyright" "lint:pnpm typecheck" "fmt:pnpm biome" "setup:uv sync"; do
  got=failed
  if (cd "$R" && REPO="$R" FAIL="${pair#*:}" just "${pair%%:*}") >/dev/null 2>&1; then got=passed; fi
  assert_eq "${pair%%:*}: a failure in a subfolder fails the recipe" "failed" "$got"
done
mkdir "$TMP/none"
cp "$KIT/templates/justfile" "$TMP/none/"
(cd "$TMP/none" && just ci) >/dev/null 2>&1
assert_eq "a repo with no stack still passes" 0 "$?"

# --- a stack without a gate -------------------------------------------------------------------------
# `just ci` passed a repo in any language it does not know, having checked nothing.
assert_contains "no stack: it is said that nothing was checked" "nothing was checked" "$(cd "$TMP/none" && just ci 2>&1)"

mkdir -p "$TMP/rust/core"
touch "$TMP/rust/core/Cargo.toml"
assert_contains "Rust is detected" "Detected stacks: rust" "$(init "$TMP/rust")"
assert_eq "and has gates" "/core cargo fmt --all --check
/core cargo clippy --workspace --all-targets --all-features -- -D warnings
/core cargo test --workspace --all-features
/core cargo build --workspace" "$(ran "$TMP/rust" ci)"

# ci <repo> — the exit code of `just ci`, and what it says
ci() { (
  cd "$1" && REPO="$1" just ci 2>&1
  echo "rc=$?"
); }
for file in pom.xml build.gradle.kts App.csproj Package.swift composer.json Gemfile mix.exs pubspec.yaml build.zig foundry.toml requirements.txt setup.py; do
  rm -rf "$TMP/other"
  mkdir -p "$TMP/other/app"
  touch "$TMP/other/app/$file" "$TMP/other/go.mod"
  log="$(init "$TMP/other")"
  assert_contains "$file: init says no gate runs it" "no gate runs app/$file" "$log"
  out="$(ci "$TMP/other")"
  assert_contains "$file: just ci names it" "./app/$file" "$out"
  assert_contains "$file: and fails" "rc=1" "$out"
done
sed -i.bak 's/^ungated := .*/ungated := ""/' "$TMP/other/justfile"
touch "$TMP/other/app/pyproject.toml"
assert_contains "with a pyproject.toml, setup.py is no stack of its own" "rc=0" "$(ci "$TMP/other")"
touch "$TMP/other/app/pom.xml"
assert_contains "a name taken off the list no longer fails" "rc=0" "$(ci "$TMP/other")"
assert_eq "nor does init bring it up" "" "$(init "$TMP/other" | grep 'no gate')"
mkdir -p "$TMP/docs/docs"
touch "$TMP/docs/docs/requirements.txt" "$TMP/docs/go.mod"
init "$TMP/docs" >/dev/null
assert_contains "the tools of a docs folder are no stack" "rc=0" "$(ci "$TMP/docs")"

ts_report
