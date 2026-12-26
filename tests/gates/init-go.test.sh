#!/usr/bin/env bash
# Gate: `mastergauge init` does what scripts/init.sh does. There are two because a repo that vendors the
# kit may have neither Go nor the npm package; until one can go, every row here runs both on the same
# repo and compares the report, the exit code and every file, with its mode and link target.
set -uo pipefail

DIR="$(cd -P "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091 # resolved relative to this file at runtime, same as every other test file
. "$DIR/../lib/assert.sh"
KIT="$(cd -P "$DIR/../.." && pwd)"

if ! command -v go >/dev/null 2>&1; then
  ts_skip "init in Go" "go not available"
  ts_report
  exit 0
fi
TMP="$(cd -P "$(mktemp -d)" && pwd)"
trap 'rm -rf "$TMP"' EXIT
(cd "$KIT" && go build -o "$TMP/mastergauge" ./cmd/mastergauge)
assert_eq "the Go version builds" "0" "$?"

# A copy of the kit, so that a bug which writes into the kit is seen, and does no harm.
mkdir "$TMP/kit"
(cd "$KIT" && git ls-files -z -co --exclude-standard | tar -cf - --null -T -) | tar -xf - -C "$TMP/kit"
export MASTERGAUGE_PREBUILT="$TMP/none"

# listing <dir> — every entry: mode, path, and link target or checksum
listing() {
  (cd "$1" && find . -path ./.mastergauge -prune -o -print | LC_ALL=C sort | while IFS= read -r f; do
    # shellcheck disable=SC2012 # one known path at a time, for its mode
    printf '%s %s ' "$(ls -ld "$f" | cut -c1-10)" "$f"
    if [ -L "$f" ]; then readlink "$f"; elif [ -f "$f" ]; then cksum <"$f"; else echo; fi
  done)
}
# same <label> <setup function> [init flags…] — run both on a repo the setup function prepares
same() {
  local label="$1" setup="$2" v=""
  shift 2
  rm -rf "$TMP/bash" "$TMP/go" "$TMP/outside"
  for v in bash go; do
    rm -rf "$TMP/repo" "$TMP/outside"
    mkdir "$TMP/repo" "$TMP/outside"
    (cd "$TMP/repo" && "$setup")
    if [ "$v" = bash ]; then
      (cd "$TMP/repo" && bash "$TMP/kit/scripts/init.sh" "$@") >"$TMP/$v.log" 2>&1
    else
      (cd "$TMP/repo" && "$TMP/mastergauge" init --kit "$TMP/kit" "$@") >"$TMP/$v.log" 2>&1
    fi
    {
      echo "rc $?"
      listing "$TMP/repo"
      listing "$TMP/outside"
    } >>"$TMP/$v.log"
  done
  assert_contains "$label: control: it ran" "Detected stacks:" "$(cat "$TMP/go.log")"
  assert_eq "$label" "" "$(diff "$TMP/bash.log" "$TMP/go.log")"
}

empty() { :; }
stacks() {
  mkdir -p web api/deep/er/too node_modules/x
  echo '{"dependencies": {"react": "1", "express" : "1"}}' >package.json
  echo 'deps = ["Django>=5", "django-stubs"]' >pyproject.toml
  echo 'module x' >go.mod
  echo 'axum = "1"' >api/Cargo.toml
  echo 'django-stubs' >web/requirements-dev.txt
  touch Dockerfile.dev api/deep/er/main.tf api/deep/er/too/x.proto node_modules/x/a.sol
}
owned() {
  mkdir -p docs .claude/hooks .claude/skills/mastergauge
  echo mine | tee AGENTS.md justfile docs/CODEOWNERS .claude/settings.json .claude/hooks/guard-bash.sh >.claude/skills/mastergauge/SKILL.md
  printf 'level = 2\nversion = "0.1.0"  # pinned\nwaivers = ["x"]\n' >.mastergauge.toml
}
unpinned() { printf 'level = 1\n' >.mastergauge.toml; }
links() {
  echo keep >../outside/f
  mkdir ../outside/d
  ln -s AGENTS.md CLAUDE.md
  ln -s ../outside/f justfile
  ln -s ../outside/d .github
  ln -s /nowhere/at-all .mastergauge.toml
}
hook_links() {
  mkdir -p .claude/hooks
  ln -s /nowhere/at-all .claude/hooks/guard-bash.sh
}
claude_outside() {
  mkdir ../outside/d
  ln -s ../outside/d .claude
}
ignores() {
  git init -q .
  echo '*.log' >.gitignore
  echo '{"scripts": {"test" : "x"}, "devDependencies": {"@biomejs/biome": "2"}}' >package.json
}
ignores_env() {
  ignores
  echo '.env' >>.gitignore
}
subfolders() {
  mkdir -p api/tools 'web admin/packages/ui' svc/a svc/b svc/a/testdata tests/fixtures/x .hidden a/b/c/d dist
  echo '{}' | tee 'web admin/package.json' 'web admin/packages/ui/package.json' tests/fixtures/x/package.json .hidden/package.json dist/package.json >a/b/c/d/package.json
  touch api/uv.lock api/pyproject.toml api/tools/pyproject.toml svc/b/go.mod svc/a/testdata/go.mod api/Dockerfile.dev svc/a/Dockerfile
  ln -s /nowhere/at-all svc/a/go.mod
}
below() {
  mkdir -p web packages/ui tools bin/cli jobs/deep fuzz crates/a
  echo '{}' | tee package.json web/package.json >packages/ui/package.json
  touch web/yarn.lock go.mod tools/go.mod bin/go.mod bin/cli/main.go pyproject.toml jobs/uv.lock jobs/deep/pyproject.toml \
    Cargo.toml fuzz/Cargo.toml fuzz/Cargo.lock crates/a/Cargo.toml Dockerfile web/Dockerfile
}
ungated() {
  mkdir -p app docs core
  touch app/pom.xml app/build.gradle.kts app/requirements.txt docs/setup.py core/Cargo.toml
}
ungated_many() {
  for i in 1 2 3 4 5 6 7 8 9 10 11 12; do mkdir "m$i" && touch "m$i/pom.xml"; done
}
ungated_own() {
  ungated
  printf 'ungated := "pom.xml"\n' >justfile
}
ungated_silent() {
  ungated
  echo 'ci:' >justfile
}
subfolders_done() {
  subfolders
  mkdir -p .github/workflows
  echo 'dir: [svc/a, svc/b]' >.github/workflows/ci.yml
  touch api/.dockerignore
}
existing() {
  mkdir web api
  echo '{}' >web/package.json
  touch web/bun.lock api/pyproject.toml api/pdm.lock
}
existing_pinned() {
  existing
  echo 20 >.nvmrc
  ln -s /nowhere/at-all api/.python-version
}
managers() {
  mkdir npm yarn bun pnpm poetry pip pip/below uv
  for d in npm yarn bun pnpm; do echo '{}' >"$d/package.json"; done
  touch npm/package-lock.json yarn/yarn.lock bun/bun.lockb pnpm/pnpm-lock.yaml poetry/pyproject.toml poetry/poetry.lock \
    pip/pyproject.toml pip/requirements.txt pip/below/pyproject.toml pip/below/requirements.txt uv/pyproject.toml uv/uv.lock
}
owned_node() {
  owned
  echo '{}' >package.json
}
odd_names() {
  mkdir 1.10 'a "b"' 'c, d' web
  echo '{}' | tee 1.10/package.json 'a "b"/package.json' 'c, d/package.json' >web/package.json
  touch web/yarn.lock
}
ci_lacks_a_job() {
  mkdir -p .github/workflows
  printf '%s\njobs:\n  python:\n' '# Written by mastergauge init for this project: python.' >.github/workflows/ci.yml
  touch go.mod pyproject.toml
}
folders() { mkdir -p justfile CLAUDE.md .mastergauge.toml; }

same "an empty repo" empty
same "an existing project" existing
same "a project on each package manager" managers
same "folders whose names YAML could misread" odd_names
same "a workflow from an earlier run that lacks a job" ci_lacks_a_job
same "a workflow to replace" ci_lacks_a_job --force
same "a workflow next to a marker that is there already" owned_node
same "an existing project with its own versions, forced" existing_pinned --force
same "every stack, with skills" stacks --with-skills --skill zig-standards
same "a dry run writes nothing" stacks --dry-run --with-hooks --with-skills
same "a repo with its own files" owned --with-hooks --with-skills
same "a repo with its own files, forced" owned --with-hooks --with-skills --force
same "a marker without a version" unpinned
same "symlinks" links
same "symlinks, forced" links --force
same "a hook that is a dangling symlink" hook_links --with-hooks
same "a .claude that links out of the repo" claude_outside --with-hooks --with-skills
same "a .gitignore without .env, forced" ignores --force
same "a .gitignore with .env" ignores_env
same "folders where files go, forced" folders --force
same "stacks in subfolders" subfolders
same "stacks in subfolders, wired already" subfolders_done
same "stacks in subfolders, dry run" subfolders --dry-run
same "projects below another" below
same "stacks without a gate" ungated
same "stacks without a gate, dry run" ungated --dry-run
same "many of them" ungated_many
same "stacks without a gate, an edited list" ungated_own
same "stacks without a gate, a justfile of its own" ungated_silent
same "a relative target" stacks --with-hooks --target .
assert_contains "and the guard lands in the repo" "place  .claude/hooks/bin/mastergauge-hook (built" "$(cat "$TMP/bash.log")"
assert_eq "never in the kit" "" "$(find "$TMP/kit/.claude" 2>/dev/null)"

for bad in "--skill nope" "--skill ../skills/mastergauge" "--target $TMP/not-there" "--nonsense"; do
  # shellcheck disable=SC2086 # two words on purpose
  assert_eq "both refuse $bad" "2 2" \
    "$(
      bash "$TMP/kit/scripts/init.sh" --target "$TMP/repo" $bad >/dev/null 2>&1
      echo $?
    ) $(
      "$TMP/mastergauge" init --kit "$TMP/kit" --target "$TMP/repo" $bad >/dev/null 2>&1
      echo $?
    )"
done
assert_eq "a mistyped target is not created" "no" "$([ -e "$TMP/not-there" ] && echo yes || echo no)"

# --- the kit it finds by itself --------------------------------------------------------------------
rm -rf "$TMP/repo"
mkdir "$TMP/repo"
"$TMP/mastergauge" init --target "$TMP/repo" >/dev/null 2>&1
assert_eq "no kit vendored: refused, and nothing is written" "2 0" "$? $(find "$TMP/repo" -mindepth 1 | wc -l | tr -d ' ')"
cp -R "$TMP/kit" "$TMP/repo/.mastergauge"
"$TMP/mastergauge" init --target "$TMP/repo" >/dev/null 2>&1
assert_eq "the vendored kit is found" "0 yes" "$? $([ -f "$TMP/repo/.mastergauge.toml" ] && echo yes)"

ts_report
