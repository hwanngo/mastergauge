#!/usr/bin/env bash
# mastergauge bootstrap — apply the kit to a repo.
#   ./scripts/init.sh [--target DIR] [--force] [--dry-run] [--with-hooks]
#                     [--with-skills] [--skill NAME]...
# Detects the stack, drops in matching templates, copies AGENTS.md + editor configs,
# writes a .mastergauge.toml marker, and prints the next steps. Idempotent: existing files are
# skipped unless --force (which replaces a symlink, never its target). --with-skills installs the Claude Code skills matching the detected
# stack; --skill adds one by name. See standards/self-audit.md to verify afterwards.
set -euo pipefail

KIT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TARGET="$PWD"
FORCE=0
DRY=0
WITH_HOOKS=0
WITH_SKILLS=0
SKILLS=""
VERSION="$(cat "$KIT/VERSION")"

while [ $# -gt 0 ]; do
  case "$1" in
  --target)
    TARGET="$2"
    shift 2
    ;;
  --force)
    FORCE=1
    shift
    ;;
  --dry-run)
    DRY=1
    shift
    ;;
  --with-hooks)
    WITH_HOOKS=1
    shift
    ;; # also install opt-in Claude Code agent hooks
  --with-skills)
    WITH_SKILLS=1
    shift
    ;; # also install the Claude Code skills matching the detected stack
  --skill)
    if [[ "${2:-}" == */* ]] || [ ! -f "$KIT/skills/${2:-}/SKILL.md" ]; then
      echo "unknown skill: '${2:-}' (see skills/CATALOG.md)" >&2
      exit 2
    fi
    SKILLS="$SKILLS $2"
    shift 2
    ;;
  -h | --help)
    sed -n '2,9p' "$0"
    exit 0
    ;;
  *)
    echo "unknown arg: $1" >&2
    exit 2
    ;;
  esac
done

if [ ! -d "$TARGET" ]; then
  echo "no such directory: $TARGET" >&2
  exit 2
fi
ROOT="$(cd "$TARGET" && pwd)" # absolute, for what runs from another folder

say() { printf '  %s\n' "$*"; }
# exists DEST — anything already there, a dangling symlink included (`-e` alone follows the link)
exists() { [ -e "$TARGET/$1" ] || [ -L "$TARGET/$1" ]; }
# ready DEST — make DEST safe to write, or say why it is skipped. A symlink is replaced, never
# written through: `CLAUDE.md -> AGENTS.md` is a common layout, and following it put the generated
# stub in AGENTS.md. A folder that links out of the repo is left alone.
ready() {
  local dir root
  dir="$(dirname "$TARGET/$1")"
  while [ ! -d "$dir" ]; do dir="$(dirname "$dir")"; done
  root="$(cd "$TARGET" && pwd -P)"
  case "$(cd "$dir" && pwd -P)/" in
  "${root%/}"/*) ;;
  *)
    say "skip   $1 (its folder links outside the repo)"
    return 1
    ;;
  esac
  if [ -d "$TARGET/$1" ] && [ ! -L "$TARGET/$1" ]; then
    say "skip   $1 (a folder has that name)"
    return 1
  fi
  mkdir -p "$(dirname "$TARGET/$1")"
  if [ -L "$TARGET/$1" ]; then rm -f "$TARGET/$1"; fi
}
# copy SRC -> TARGET/DEST unless it exists (or --force); honors --dry-run
place() {
  local src="$1" dest="$2" abs="$TARGET/$2"
  if exists "$dest" && [ "$FORCE" -eq 0 ]; then
    say "skip   $dest (exists)"
    return
  fi
  if [ "$DRY" -eq 1 ]; then
    say "would  $dest"
    return
  fi
  ready "$dest" || return 0
  cp "$KIT/$src" "$abs"
  say "place  $dest"
}

# pin SRC DEST LOCKFILE — place a runtime pin, but only in a new project. The template names the latest
# version, and a project with a lockfile has a team that runs another: --force does not change that.
pin() {
  if [ -z "$3" ]; then
    place "$1" "$2"
  elif exists "$2"; then
    say "skip   $2 (exists)"
  else
    say "note   $2: not placed, since $3 shows an existing project; write the version your team runs in it"
  fi
}

# write heredoc (stdin) -> TARGET/DEST unless it exists (or --force); honors --dry-run. Used for the
# generated per-tool pointer files so the kit itself ships no root clutter — only AGENTS.md.
gen() {
  local dest="$1" abs="$TARGET/$1"
  if exists "$dest" && [ "$FORCE" -eq 0 ]; then
    say "skip   $dest (exists)"
    cat >/dev/null
    return
  fi
  if [ "$DRY" -eq 1 ]; then
    say "would  $dest"
    cat >/dev/null
    return
  fi
  if ! ready "$dest"; then
    cat >/dev/null
    return
  fi
  cat >"$abs"
  say "gen    $dest"
}

echo "mastergauge v$VERSION → $TARGET"
[ "$DRY" -eq 1 ] && echo "(dry run — no files written)"

# kit location relative to the target — normally the vendored `.mastergauge/` submodule. The canonical
# standards live there, NOT at the target root, so AGENTS.md's standards/ links must point at it.
KIT_REL="${KIT#"$ROOT"/}"
case "$KIT_REL" in /* | "$KIT") KIT_REL=".mastergauge" ;; esac

# --- universal ---
# AGENTS.md is the one instruction file we copy to the target root. The kit ships a single copy
# whose standards/ paths are root-relative (true in the kit); here they are rewritten to the
# vendored kit so they resolve in the adopted repo, where the docs live in $KIT_REL/standards/.
# All THREE lexical contexts are rewritten, not just link destinations:
#   `](standards/`  link targets      — resolve to a real file
#   `[standards/`   link texts        — otherwise the displayed path contradicts the target
#   '`standards/'   code spans        — the "Where things are" routing table, which is how an
#                                       agent picks a standard to open; unrewritten it names
#                                       directories that do not exist in an adopter
# Verified against the shipped AGENTS.md: every standards/ occurrence is in one of those three
# contexts, so there are no false positives. tests/gates/init-adopt-links.test.sh asserts on the
# INSTALLED copy that none survives and that every rewritten target exists.
if exists AGENTS.md && [ "$FORCE" -eq 0 ]; then
  say "skip   AGENTS.md (exists)"
elif [ "$DRY" -eq 1 ]; then
  say "would  AGENTS.md"
elif ready AGENTS.md; then
  cp "$KIT/AGENTS.md" "$TARGET/AGENTS.md"
  sed -i.bak -E "s#(\]\(|\[|\`)standards/#\1${KIT_REL}/standards/#g" "$TARGET/AGENTS.md" && rm -f "$TARGET/AGENTS.md.bak"
  say "place  AGENTS.md (standards link targets, texts and code spans → ${KIT_REL}/standards/)"
fi

# per-tool pointer files — generated single-source, all defer to AGENTS.md (which routes to the
# standards) so Gemini / Cursor / Copilot / opencode pick up the same rules. Nothing to copy by hand.
gen CLAUDE.md <<'EOF'
# CLAUDE.md

This repository follows **mastergauge**. The canonical instructions live in [`AGENTS.md`](AGENTS.md)
(it routes to the relevant standard) — read it first.

@AGENTS.md
EOF
gen GEMINI.md <<'EOF'
# GEMINI.md

This repository follows **mastergauge**. Before writing or reviewing code, **read
[`AGENTS.md`](AGENTS.md)** — the canonical instructions, which route to the relevant standard. Treat
them as mandatory; `AGENTS.md` is the single source of truth and this file only points at it.
EOF
gen .github/copilot-instructions.md <<'EOF'
# GitHub Copilot — mastergauge instructions

This repository follows **mastergauge**. Before suggesting or editing code, read and follow
[`AGENTS.md`](../AGENTS.md) — the canonical hard rules, which route to the relevant standard.
`AGENTS.md` is the single source of truth.
EOF
gen opencode.json <<'EOF'
{
  "$schema": "https://opencode.ai/config.json",
  "instructions": ["AGENTS.md"]
}
EOF
gen .cursor/rules/mastergauge.mdc <<'EOF'
---
description: mastergauge engineering standards — hard rules, tooling, and gates for this repo
alwaysApply: true
---

This repository follows **mastergauge**. Read and follow [`AGENTS.md`](../../AGENTS.md) — the canonical
hard rules, which route to the relevant standard. It defines the package managers, formatters/
linters, type-checking, CI hardening, and commit hygiene this repo enforces. `AGENTS.md` is the
single source of truth.
EOF

place .editorconfig .editorconfig
place .gitattributes .gitattributes
# An existing .gitignore is the team's own, so not even --force replaces it.
if ! exists .gitignore; then
  place templates/gitignore .gitignore
else
  say "skip   .gitignore (exists)"
  # Asked without the developer's global ignore file, which protects nobody else.
  rc=0
  git -C "$TARGET" -c core.excludesFile=/dev/null check-ignore -q --no-index .env 2>/dev/null || rc=$?
  if [ "$rc" -eq 1 ]; then say "note   .gitignore does not cover .env: merge templates/gitignore into it"; fi
fi
place templates/pre-commit-config.yaml .pre-commit-config.yaml
place templates/justfile justfile
place templates/dependabot.yml .github/dependabot.yml
# GitHub reads .github/ first, so a placeholder there would switch off a CODEOWNERS kept elsewhere.
if exists CODEOWNERS || exists docs/CODEOWNERS; then
  say "skip   .github/CODEOWNERS (this repo keeps one elsewhere)"
else
  place templates/github/CODEOWNERS .github/CODEOWNERS
fi
place templates/github/pull_request_template.md .github/PULL_REQUEST_TEMPLATE.md
place templates/SECURITY.md SECURITY.md
# collaboration.md's repo-meta checklist requires PR/issue templates, and the kit ships three issue
# forms — but nothing placed them, so every adopter silently ended up without the issue half of a
# checklist item the kit enforces. place() copies one file and mkdir -p's its parent, so the forms
# are listed individually rather than copied as a tree.
place templates/github/ISSUE_TEMPLATE/bug_report.yml .github/ISSUE_TEMPLATE/bug_report.yml
place templates/github/ISSUE_TEMPLATE/feature_request.yml .github/ISSUE_TEMPLATE/feature_request.yml
place templates/github/ISSUE_TEMPLATE/config.yml .github/ISSUE_TEMPLATE/config.yml

STACKS=""
detect() { STACKS="$STACKS $1"; }

# --- per-stack ---
# projects NAME… — the folders holding a file of that name: empty for the repo's root, else ending in a
# slash. A manifest covers those below it, as a workspace does, except the ones own_project names.
# Folders of installed, generated and test data are not the repo's own projects. templates/justfile has
# this too.
projects() {
  local dir top=""
  local names=(-name "$1")
  if [ $# -gt 1 ]; then names+=(-o -name "$2"); fi
  (cd "$TARGET" && find . -maxdepth 4 \( -name '.?*' -o -name node_modules -o -name vendor -o -name testdata \
    -o -name fixtures -o -name dist -o -name build \) -prune -o ! -type d \( "${names[@]}" \) -print 2>/dev/null) |
    sed 's#[^/]*$##' | LC_ALL=C sort -u | while IFS= read -r dir; do
      if [ -z "$top" ] || [ "${dir#"$top"}" = "$dir" ]; then
        top="$dir"
      elif ! own_project "$1" "${dir#./}"; then
        continue
      fi
      printf '%s\n' "${dir#./}"
    done
}
# manager NAME DIR — set $pm to the package manager a project uses and $lock to the file that shows it, or
# fail. The justfile tells them apart the same way.
manager() {
  local entry files="uv.lock:uv poetry.lock:poetry pdm.lock:pdm Pipfile.lock:pipenv requirements.txt:pip"
  if [ "$1" = package.json ]; then files="pnpm-lock.yaml:pnpm package-lock.json:npm yarn.lock:yarn bun.lock:bun bun.lockb:bun"; fi
  pm="" lock=""
  for entry in $files; do
    if [ -e "$TARGET/$2${entry%:*}" ]; then
      pm="${entry#*:}" lock="$2${entry%:*}"
      return 0
    fi
  done
  return 1
}
# keeps STANDARD — say what an existing project on another manager has to do, and what a new one gets
keeps() {
  if [ -z "$pm" ] || [ "$pm" = "$1" ]; then return 0; fi
  local also="CI, Dependabot"
  if [ "$CI_NEW" -eq 1 ]; then also=Dependabot; fi
  say "note   $lock: this project keeps $pm, and the justfile runs on it; put it in place of $1 in $also and pre-commit too. Why a new project gets $1, and how to move: standards/practices/dependencies.md §1"
}
# own_project NAME DIR — a manifest below another that is a project of its own: it has a lockfile, or it
# is a Go module with code in it (one without code only pins tools)
own_project() {
  local dir="$TARGET/$2"
  case "$1" in
  pyproject.toml | package.json) manager "$1" "$2" && [ "$pm" != pip ] ;;
  Cargo.toml) [ -e "${dir}Cargo.lock" ] ;;
  go.mod) [ -n "$(find "$dir" -name '*.go' -print 2>/dev/null | head -n 1)" ] ;;
  *) false ;;
  esac
}
# --- CI: a workflow with only the jobs of this project ---
CI_FILE=.github/workflows/ci.yml
CI_NEW=0
if ! exists "$CI_FILE" || [ "$FORCE" -eq 1 ]; then CI_NEW=1; fi
CI_JOBS="" # name|manager|folders, a line each
CI_HASHES=""
# ci_job STACK MANIFEST STANDARD — a job for the projects in $dirs, or one for each package manager when
# they use several. STANDARD is the manager of a project that shows none; no MANIFEST: there is no choice.
ci_job() {
  local dir m name list lines="" managers=""
  while IFS= read -r dir; do
    if [ -z "$2" ] || ! manager "$2" "$dir"; then pm="$3"; fi
    lines="$lines$pm $dir
"
    case " $managers " in *" $pm "*) ;; *) managers="$managers $pm" ;; esac
  done <<<"$dirs"
  for m in $managers; do
    name="$1"
    if [ "$managers" != " $m" ]; then name="$1-$m"; fi
    list="$(sed -n "s/^$m //p" <<<"$lines")"
    wire "$name" "$list"
    CI_JOBS="$CI_JOBS$name|$m|$(folders "$list")
"
  done
}
# folders DIRS — them as a YAML list; a name that YAML could read as something else is quoted
folders() {
  local dir list=""
  while IFS= read -r dir; do
    dir="${dir%/}"
    case "${dir:=.}" in
    [!A-Za-z._]* | *[!A-Za-z0-9\ ._/-]*)
      dir="${dir//\\/\\\\}"
      dir="\"${dir//\"/\\\"}\""
      ;;
    esac
    list="$list, $dir"
  done <<<"$1"
  printf '[%s]' "${list#, }"
}
# template_job NAME — a job of the CI template
template_job() { awk -v job="  $1:" '/^  [^ ]/ { on = ($0 == job) } on' "$KIT/templates/github/workflows/ci.yml"; }
ci_yml() {
  local name m list all="" template="$KIT/templates/github/workflows/ci.yml"
  while IFS='|' read -r name m list; do if [ -n "$name" ]; then all="$all, $name"; fi; done <<<"$CI_JOBS"
  echo "# Written by mastergauge init for this project: ${all#, }."
  echo "# It is yours to edit. To have it written again, say after adding a stack, delete it and re-run init."
  echo "# Before the first commit, pin every action to a commit SHA:  pinact run"
  sed -n '/^name:/,/^  python:$/p' "$template" | sed '$d'
  while IFS='|' read -r name m list; do
    if [ -z "$name" ]; then continue; fi
    case "$m" in
    uv) template_job python ;;
    pnpm) template_job node ;;
    go) template_job go ;;
    cargo) template_job rust ;;
    *) cat "$KIT/templates/github/ci-jobs/$m.yml" ;;
    esac | sed -e :a -e '/^\n*$/{$d;N;ba' -e '}' | NAME="$name" LIST="$list" awk '
      NR == 1 { print "  " ENVIRON["NAME"] ":"; next }
      /^        dir: \[\.\]/ { print "        dir: " ENVIRON["LIST"]; next }
      { print }'
    echo
  done <<<"$CI_JOBS"
  sed -n '/^  # The ONE required/,$p' "$template" | sed "s/^    needs: .*/    needs: [mastergauge-sync$all]/"
}
sha256() { if command -v sha256sum >/dev/null 2>&1; then sha256sum; else shasum -a 256; fi | cut -d' ' -f1; }
write_ci() {
  if [ -z "$CI_JOBS" ]; then
    place templates/github/workflows/ci.yml "$CI_FILE" # no stack yet: every job, to choose from
  elif [ "$CI_NEW" -eq 0 ]; then
    say "skip   $CI_FILE (exists)"
  elif [ "$DRY" -eq 1 ]; then
    say "would  $CI_FILE"
  elif ready "$CI_FILE"; then
    ci_yml >"$TARGET/$CI_FILE"
    say "write  $CI_FILE (jobs: $(sed -n 's/|.*//p' <<<"$CI_JOBS" | paste -sd' ' -))"
    # What check-sync will find once `pinact run` has put a commit SHA in place of every tag.
    CI_HASHES="$(sed -E 's/(uses:[[:space:]]*[^@[:space:]]+)@[^[:space:]]+([[:space:]]+#.*)?$/\1@SHA/' "$TARGET/$CI_FILE" | sha256) :: $(sha256 <"$KIT/templates/github/workflows/ci.yml")"
  fi
}
# wire JOB DIRS — a stack outside the root: say which folders its CI job has to run in
wire() {
  local list
  if [ "$CI_NEW" -eq 0 ] && grep -qs '^# Written by mastergauge init' "$TARGET/$CI_FILE" && ! grep -q "^  $1:" "$TARGET/$CI_FILE"; then
    say "note   $CI_FILE has no $1 job: delete the file and re-run init to have it written again"
    return 0
  fi
  if [ -z "$2" ]; then return 0; fi
  list="dir: $(folders "$2")"
  if [ "$CI_NEW" -eq 1 ]; then
    say "note   set the folders of the $1 job in .github/dependabot.yml: ${list#dir: }"
  elif ! grep -qsF "$list" "$TARGET/$CI_FILE"; then
    say "note   set $list for the $1 job in $CI_FILE, and its folders in .github/dependabot.yml"
  fi
}
# found NAME… — set $dirs to the projects, or fail when there are none
found() { dirs="$(projects "$@" && echo .)" && dirs="${dirs%.}" && [ -n "$dirs" ] && dirs="${dirs%?}"; }

if found pyproject.toml uv.lock; then
  detect python
  while IFS= read -r dir; do
    manager pyproject.toml "$dir" || :
    # uv looks no higher than the project
    pin templates/python-version "$dir.python-version" "$lock"
    say "note   merge templates/pyproject-snippet.toml into ${dir}pyproject.toml"
    keeps uv
    if [ -n "$pm" ] && [ "$pm" != uv ]; then say "note   ${dir}pyproject.toml: the gates need ruff, pytest and pyright among its $pm dependencies"; fi
  done <<<"$dirs"
  ci_job python pyproject.toml uv
fi
if found package.json; then
  detect node
  place templates/biome.json biome.json
  while IFS= read -r dir; do
    if manager package.json "$dir"; then break; fi
  done <<<"$dirs"
  pin templates/nvmrc .nvmrc "$lock"
  while IFS= read -r dir; do
    manifest="${dir}package.json"
    manager package.json "$dir" || :
    keeps pnpm
    case "$pm" in
    npm) add="npm install -D -E" ;;
    yarn) add="yarn add -D -E" ;;
    bun) add="bun add -d -E" ;;
    *) add="pnpm add -D -E" ;;
    esac
    grep -qs '"@biomejs/biome"' "$TARGET/$manifest" ||
      say "note   $manifest: the lint gate needs Biome: $add @biomejs/biome"
    if [ "${pm:-pnpm}" = pnpm ] && ! grep -qs '"packageManager"' "$TARGET/$manifest"; then
      say "note   $manifest: CI installs the pnpm it names: \"packageManager\": \"pnpm@<version>\""
    fi
    missing=""
    for script in typecheck test build; do
      grep -qsE "\"$script\"[[:space:]]*:" "$TARGET/$manifest" || missing="$missing $script"
    done
    if [ -n "$missing" ]; then say "note   $manifest: the gates need these scripts:$missing"; fi
  done <<<"$dirs"
  ci_job node package.json pnpm
fi
if found go.mod; then
  detect go
  place templates/golangci.yml .golangci.yml
  ci_job go "" go
fi
if found Cargo.toml; then
  detect rust
  ci_job rust "" cargo
fi
if found 'Dockerfile*'; then
  detect docker
  place templates/dockerignore .dockerignore
  while IFS= read -r dir; do
    if [ -n "$dir" ] && ! exists "$dir.dockerignore"; then
      say "note   copy .dockerignore to $dir if that folder is a build context"
    fi
  done <<<"$dirs"
fi

# ungated — the files of stacks that `just ci` fails on, having no recipe for them. The justfile holds the
# list, so one the team edited is respected, and a justfile of their own without the list says nothing.
ungated() (
  set -f # the names are patterns for find
  local list="$TARGET/justfile" names=() name found
  [ -f "$list" ] || list="$KIT/templates/justfile"
  # shellcheck disable=SC2013 # words are what is wanted
  for name in $(sed -n 's/^ungated := "\(.*\)"$/\1/p' "$list"); do
    case "$name" in requirements.txt | setup.py) if (found pyproject.toml); then continue; fi ;; esac
    names+=(-o -name "$name")
  done
  [ "${#names[@]}" -gt 0 ] || return 0
  found="$(cd "$TARGET" && find . -maxdepth 4 \( -name '.?*' -o -name node_modules -o -name vendor -o -name testdata \
    -o -name fixtures -o -name dist -o -name build -o -name docs \) -prune -o ! -type d \( -name '' "${names[@]}" \) -print 2>/dev/null |
    sed 's#^\./##' | LC_ALL=C sort)"
  sed -n '1,10p' <<<"$found" | paste -sd, - | sed 's/,/, /g'
)
files="$(ungated)"
if [ -n "$files" ]; then say "note   no gate runs $files: add its commands to justfile and .github/workflows/ci.yml"; fi

write_ci

# keep the machine list (for the TOML marker) separate from the human banner — reusing one var
# word-split the prose "(none detected…)" into the stacks array.
STACKS="$(echo "$STACKS" | xargs || true)"
STACKS_DISPLAY="${STACKS:-(none detected — pass the templates you need manually)}"

# go_guards — put the Go guards beside the bash ones, which then hand over to them: built from the kit's
# source where Go is installed, else the prebuilt binary of the npm package. With neither, the bash
# guards do the work themselves. Replaced on every run, so a new pin never keeps an old binary. The
# folder ignores itself: a binary runs on one platform only, so it must not reach a teammate through git.
go_guards() {
  local dir=".claude/hooks/bin" bin prebuilt from
  bin="$dir/mastergauge-hook"
  prebuilt="${MASTERGAUGE_PREBUILT:-$KIT/prebuilt}/mastergauge-hook-$(uname -s | tr '[:upper:]' '[:lower:]')-$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')"
  if [ -d "$KIT/cmd/mastergauge-hook" ] && command -v go >/dev/null 2>&1; then
    from="built from the kit's source"
  elif [ "$("$prebuilt" --version 2>/dev/null)" = "$VERSION" ]; then
    from="prebuilt"
  else
    say "note   using the bash guards (install Go and re-run for the stricter Go ones)"
    return
  fi
  if [ "$DRY" -eq 1 ]; then
    say "would  $bin ($from)"
    return
  fi
  ready "$bin" || return 0
  rm -f "${TARGET:?}/${bin:?}"
  if [ "$from" = prebuilt ]; then
    cp "$prebuilt" "$TARGET/$bin"
  elif ! (cd "$KIT" && CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w -X main.version=$VERSION" \
    -o "$ROOT/$bin" ./cmd/mastergauge-hook) >/dev/null 2>&1; then
    say "note   the Go guards did not build, using the bash ones (see: cd $KIT_REL && go build ./cmd/mastergauge-hook)"
    return
  fi
  echo '*' >"$TARGET/$dir/.gitignore"
  say "place  $bin ($from)"
}

# --- opt-in Claude Code agent hooks ---
if [ "$WITH_HOOKS" -eq 1 ]; then
  for h in "$KIT"/hooks/*.sh; do
    [ -e "$h" ] || continue
    name="$(basename "$h")"
    dest=".claude/hooks/$name"
    place "hooks/$name" "$dest"
    if [ "$DRY" -eq 0 ]; then chmod +x "$TARGET/$dest" 2>/dev/null || true; fi # absent when skipped
  done
  # hooks/lib/*.sh — shared libraries the hooks above source at runtime (e.g. secret-paths.sh).
  # Without these, a sourced-but-missing library degrades the hook silently.
  for h in "$KIT"/hooks/lib/*.sh; do
    [ -e "$h" ] || continue
    dest=".claude/hooks/lib/$(basename "$h")"
    place "hooks/lib/$(basename "$h")" "$dest"
    if [ "$DRY" -eq 0 ]; then chmod +x "$TARGET/$dest" 2>/dev/null || true; fi # absent when skipped
  done
  go_guards
  # never clobber an existing settings file — place if absent, else tell the user to merge
  if exists .claude/settings.json; then
    say "note   merge templates/claude-settings.json into .claude/settings.json"
  else
    place templates/claude-settings.json .claude/settings.json
  fi
fi

# --- opt-in Claude Code skills ---
# Installing all of them is not free: Claude Code gives the skill listing a small share of the
# context and cuts descriptions short past it, so the ones that matter stop triggering. Hence a
# base set plus what the repo's own manifests ask for.
if [ "$WITH_SKILLS" -eq 1 ]; then
  # One walk, reused by every check below. .claude is pruned so that the hooks installed above do
  # not make every adopter look like a shell project.
  repo_files="$(find "$TARGET/." -maxdepth 4 \( -name node_modules -o -name .git -o -name .claude \
    -o -name .mastergauge -o -name vendor -o -name .venv \) -prune -o -type f -print 2>/dev/null || true)"
  # has <name-regex> — a file with that basename exists
  has() { grep -qE "/($1)\$" <<<"$repo_files"; }
  # dep <name-regex> <content-regex> — a file with that basename mentions it
  dep() {
    local f
    while IFS= read -r f; do
      if [ -n "$f" ] && grep -qE -- "$2" "$f" 2>/dev/null; then return 0; fi
    done <<<"$(grep -E "/($1)\$" <<<"$repo_files" || true)"
    return 1
  }
  want() { SKILLS="$SKILLS $1-standards"; }
  js() { dep 'package\.json' "\"($1)\"[[:space:]]*:"; }

  SKILLS="mastergauge$SKILLS"
  for s in ci-cd code-quality git-workflow security testing-strategy; do want "$s"; done

  py='pyproject\.toml|requirements[^/]*\.txt|setup\.py|uv\.lock'
  if has "$py"; then want python; fi
  # `-` counts as part of the name, so `django-stubs` alone is not a Django project
  if dep "$py" '(^|[^A-Za-z-])[Ff]ast[Aa][Pp][Ii]([^A-Za-z-]|$)'; then want fastapi; fi
  if dep "$py" '(^|[^A-Za-z-])[Ll]itestar([^A-Za-z-]|$)'; then want litestar; fi
  if dep "$py" '(^|[^A-Za-z-])[Dd]jango([^A-Za-z-]|$)'; then want django; fi
  if has 'package\.json'; then want typescript; fi
  for s in react next nuxt svelte vue astro react-native; do if js "$s"; then want "$s"; fi; done
  if js '@angular/core'; then want angular; fi
  if js 'solid-js'; then want solid; fi
  if js 'express|fastify|@nestjs/core|hono|koa'; then want node-backend; fi
  if js 'react|next|nuxt|svelte|vue|astro|@angular/core|solid-js'; then want accessibility; fi
  if has 'go\.mod'; then want go; fi
  if dep 'go\.mod' 'gin-gonic/gin'; then want gin; fi
  if has 'Cargo\.toml'; then want rust; fi
  if dep 'Cargo\.toml' '^axum[[:space:].=]'; then want axum; fi
  jvm='pom\.xml|build\.gradle(\.kts)?|libs\.versions\.toml'
  if has "$jvm"; then want java-kotlin; fi
  if dep "$jvm" 'org\.springframework\.boot'; then want spring-boot; fi
  if dep "$jvm" 'androidx\.compose'; then want jetpack-compose; fi
  if has '[^/]*\.csproj'; then want csharp; fi
  if dep '[^/]*\.csproj' 'Microsoft\.NET\.Sdk\.Web'; then want aspnet-core; fi
  if has 'Package\.swift|project\.pbxproj'; then want swift; fi
  if has 'project\.pbxproj'; then want swiftui; fi
  if has 'composer\.json'; then want php; fi
  if dep 'composer\.json' '"laravel/framework"'; then want laravel; fi
  if has 'Gemfile'; then want ruby; fi
  if dep 'Gemfile' "gem ['\"]rails['\"]"; then want rails; fi
  if has 'mix\.exs'; then want elixir; fi
  if dep 'mix\.exs' ':phoenix,'; then want phoenix; fi
  if has 'pubspec\.yaml'; then want flutter; fi
  if has 'build\.zig'; then want zig; fi
  if has '[^/]*\.sol'; then want solidity; fi
  if has '[^/]*\.sh'; then want shell; fi
  if has 'Dockerfile[^/]*|(docker-)?compose[^/]*\.ya?ml'; then want docker; fi
  if has '[^/]*\.tf'; then want terraform; fi
  if has 'Chart\.yaml|kustomization\.ya?ml'; then want kubernetes; fi
  if has 'turbo\.json|nx\.json|pnpm-workspace\.yaml'; then want monorepo; fi
  if has 'schema\.prisma|alembic\.ini|[^/]*\.sql'; then want database; fi
  if has '[^/]*\.proto'; then want grpc; fi
  if has '[^/]*\.(graphql|gql)'; then want graphql; fi
  if has 'dbt_project\.yml'; then want data-engineering; fi
fi

# Same install-time rewrite as AGENTS.md, for the same reason: the kit's standards/ paths do not
# exist in an adopter. A link is relative to the installed SKILL.md, three levels down; everything
# else is a path the agent opens from the repo root. The third rule's leading class is what keeps
# names such as `golang-standards/project-layout` out of it.
# shellcheck disable=SC2086 # word-split on purpose: a space-separated list of skill names
for s in $(printf '%s\n' $SKILLS | LC_ALL=C sort -u); do
  dest=".claude/skills/$s/SKILL.md"
  if exists "$dest" && [ "$FORCE" -eq 0 ]; then
    say "skip   $dest (exists)"
  elif [ "$DRY" -eq 1 ]; then
    say "would  $dest"
  elif ready "$dest"; then
    sed -E -e "s#\]\(\.\./\.\./standards/#](../../../${KIT_REL}/standards/#g" \
      -e "s#(\.\./\.\./)standards/#${KIT_REL}/standards/#g" \
      -e "s#(^|[^A-Za-z0-9./_-])standards/#\1${KIT_REL}/standards/#g" \
      "$KIT/skills/$s/SKILL.md" >"$TARGET/$dest"
    say "place  $dest"
  fi
done

# --- marker (idempotent: don't clobber a user's level/waivers on re-run) ---
if [ "$DRY" -eq 1 ]; then
  say "would  .mastergauge.toml"
elif [ -f "$TARGET/.mastergauge.toml" ] && [ ! -L "$TARGET/.mastergauge.toml" ]; then
  # Refresh only the pinned version, --force or not: level, waivers and diverge are reviewed
  # statements a person wrote, not something the kit placed.
  if grep -qE '^version[[:space:]]*=' "$TARGET/.mastergauge.toml"; then
    sed -i.bak -E "s/^version[[:space:]]*=.*/version = \"$VERSION\"/" "$TARGET/.mastergauge.toml" && rm -f "$TARGET/.mastergauge.toml.bak"
  else
    marker="$(cat "$TARGET/.mastergauge.toml")"
    printf 'version = "%s"\n%s\n' "$VERSION" "$marker" >"$TARGET/.mastergauge.toml"
  fi
  say "update .mastergauge.toml (version → $VERSION; level/waivers preserved)"
elif ready .mastergauge.toml; then
  cat >"$TARGET/.mastergauge.toml" <<EOF
# Tracks which mastergauge version/stacks/level this repo adopts. See mastergauge/scripts/check-sync.sh.
version = "$VERSION"
stacks = [$(echo "$STACKS" | tr ' ' '\n' | grep -v '^$' | sed 's/.*/"&"/' | paste -sd, -)]
level = 0            # maturity level you actually conform to today (see ${KIT_REL}/standards/self-audit.md): 0=none yet, 1=Hygiene .. 4=Scale-up — a claim, not a goal. init.sh scaffolds the config; it does not verify a single item, so 0 is the only honest starting value. Score the checklist yourself and raise it only once every item up to it is genuinely ✅
waivers = []         # documented, reviewed exceptions
EOF
  if [ -n "$CI_HASHES" ]; then
    printf 'diverge = [          # files that differ from the kit on purpose, with the content that was reviewed\n  "%s :: %s :: written by init for this project, then pinned with pinact",\n]\n' "$CI_FILE" "$CI_HASHES" >>"$TARGET/.mastergauge.toml"
    CI_HASHES=""
  fi
  say "place  .mastergauge.toml"
fi

if [ -n "$CI_HASHES" ]; then
  say "note   after pinact run, declare $CI_FILE in .mastergauge.toml: ${KIT_REL}/scripts/check-sync.sh --print-diverge $CI_FILE"
fi
cat <<EOF

Detected stacks: $STACKS_DISPLAY

Next:
  1. Fill in the Project block of AGENTS.md (name, description, stack).
  2. Pin GitHub Actions to SHA:  pinact run
  3. Install hooks:  pre-commit install   (and run: pre-commit run --all-files)
  4. Score the repo against ${KIT_REL}/standards/self-audit.md and close gaps.
EOF
if [ "$WITH_HOOKS" -eq 1 ]; then
  echo "  5. Review .claude/settings.json + .claude/hooks/ (agent hooks run shell on your machine)."
fi
exit 0
