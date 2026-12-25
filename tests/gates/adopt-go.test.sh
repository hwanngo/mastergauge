#!/usr/bin/env bash
# Gate: `mastergauge adopt` does what scripts/bootstrap.sh does. There are two because a clone of the kit
# may have neither Go nor the npm package. Every row runs both on the same repo and compares whether they
# succeed, the commit they pin, the index, and every file they leave. What they print differs.
set -uo pipefail

DIR="$(cd -P "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091 # resolved relative to this file at runtime
. "$DIR/../lib/assert.sh"
KIT="$(cd -P "$DIR/../.." && pwd)"

if ! command -v go >/dev/null 2>&1; then
  ts_skip "adopt in Go" "go not available"
  ts_report
  exit 0
fi
TMP="$(cd -P "$(mktemp -d)" && pwd)"
trap 'rm -rf "$TMP"' EXIT
VERSION="$(cat "$KIT/VERSION")"
(cd "$KIT" && go build -ldflags "-X main.version=$VERSION" -o "$TMP/mastergauge" ./cmd/mastergauge)
assert_eq "the command builds" "0" "$?"
export MASTERGAUGE_PREBUILT="$TMP/none"

# Same isolation as bootstrap-pin.test.sh: local-path submodules need protocol.file.allow.
export GIT_CONFIG_GLOBAL="$TMP/gitconfig"
git config --file "$GIT_CONFIG_GLOBAL" protocol.file.allow always
git config --file "$GIT_CONFIG_GLOBAL" user.email "mastergauge-test@example.invalid"
git config --file "$GIT_CONFIG_GLOBAL" user.name "mastergauge test"
git config --file "$GIT_CONFIG_GLOBAL" init.defaultBranch main
git config --file "$GIT_CONFIG_GLOBAL" url."file://$TMP/kit".insteadOf https://github.com/hwanngo/mastergauge.git

# Fixed dates, so that the same commit has the same hash in every repo made here.
export GIT_AUTHOR_DATE="2026-01-01T00:00:00Z" GIT_COMMITTER_DATE="2026-01-01T00:00:00Z"

# The kit's remote: a release tag, a branch, and a newer commit. Only what init reads, to keep it quick.
git init -q "$TMP/kit"
(cd "$KIT" && git ls-files -z -co --exclude-standard VERSION AGENTS.md .editorconfig .gitattributes scripts templates hooks skills | tar -cf - --null -T -) | tar -xf - -C "$TMP/kit"
git -C "$TMP/kit" add -A -f
git -C "$TMP/kit" commit -q -m release
git -C "$TMP/kit" tag "v$VERSION"
git -C "$TMP/kit" branch side
git -C "$TMP/kit" commit -q --allow-empty -m newer
newer="$(git -C "$TMP/kit" rev-parse HEAD)"
release="$(git -C "$TMP/kit" rev-parse "v$VERSION")"
git clone -q "$TMP/kit" "$TMP/untagged-clone"
git -C "$TMP/untagged-clone" tag -d "v$VERSION" >/dev/null

adopt() { # adopt <bash|go> [flags…]
  local v="$1"
  shift
  if [ "$v" = bash ]; then
    bash "$TMP/kit/scripts/bootstrap.sh" --url https://github.com/hwanngo/mastergauge.git "$@"
  else
    "$TMP/mastergauge" adopt "$@"
  fi
}
listing() {
  git -C "$1" status --porcelain
  git -C "$1" ls-files -s
  git -C "$1/.mastergauge" rev-parse --show-prefix HEAD 2>/dev/null
  git -C "$1" rev-parse --git-path modules/.mastergauge | (cd "$1" && read -r store && [ -e "$store" ] && echo stored)
  (cd "$1" && find . \( -path ./.git -o -path ./.mastergauge/.git -o -path ./.mastergauge/\* \) -prune -o \( -type f -exec cksum {} + -o -print \) | LC_ALL=C sort)
}
# same <label> <setup function> <folder to run in> [flags…]
same() {
  local label="$1" setup="$2" from="$3" v=""
  shift 3
  for v in bash go; do
    rm -rf "${TMP:?}/repo" "$TMP/origin"
    git init -q "$TMP/repo"
    git -C "$TMP/repo" commit -q --allow-empty -m init
    (cd "$TMP/repo" && "$setup") >/dev/null 2>&1
    (cd "$TMP/repo/$from" && adopt "$v" "$@") >"$TMP/$v.log" 2>&1
    rc=$?
    {
      [ "$rc" -eq 0 ] && echo succeeded || echo failed
      listing "$(git -C "$TMP/repo/$from" rev-parse --show-toplevel)"
    } >"$TMP/$v.state"
  done
  assert_eq "$label" "" "$(diff "$TMP/bash.state" "$TMP/go.state")"
}
# went <succeeded|failed> <pinned commit, or nothing> — what the Go version did in the last row
went() {
  assert_eq "  which is: $1${2:+, at the right commit}" "$1 $2" \
    "$(head -1 "$TMP/go.state") $(git -C "$TMP/repo/${3:-.}" ls-files -s .mastergauge | awk '{ print $2 }')"
}

fresh() { :; }
subfolder() { mkdir -p a/b; }
adopted() {
  adopt bash --ref "v$VERSION"
  git add -A
  git commit -q -m adopt
}
cloned() {
  adopted
  mv "$TMP/repo" "$TMP/origin"
  git clone -q "$TMP/origin" "$TMP/repo"
}
stray() { mkdir .mastergauge && echo x >.mastergauge/f; }
other_submodule() { git submodule add "$TMP/untagged-clone" other; }
worktree() { git worktree add -q wt; }
owned() { echo mine >AGENTS.md; }

same "a fresh repo gets this version's tag" fresh .
went succeeded "$release"
same "with options for init" owned . --with-hooks --with-skills --force
went succeeded "$release"
same "a branch" fresh . --ref main
went succeeded "$newer"
same "a branch the clone does not check out" fresh . --ref side
went succeeded "$release"
same "a commit" fresh . --ref "$newer"
went succeeded "$newer"
same "from a subfolder" subfolder a/b
went succeeded "$release"
same "an unknown ref" fresh . --ref nope
went failed ""
assert_eq "  and git sees no change" "" "$(git -C "$TMP/repo" status --porcelain)"
assert_contains "  the message gives a ref that works" "--ref $(git -C "$TMP/kit" rev-parse --short HEAD)" "$(cat "$TMP/go.log")"
assert_contains "  and the tags there are" "Its tags: v$VERSION" "$(cat "$TMP/go.log")"
same "an unknown ref, unpinned" fresh . --ref nope --allow-unpinned
went succeeded "$newer"
same "an unknown ref keeps another submodule" other_submodule . --ref nope
went failed ""
same "an unknown ref in a linked worktree" worktree wt --ref nope
went failed "" wt
same "a linked worktree" worktree wt
went succeeded "$release" wt
same "an adopted repo keeps its pin" adopted .
went succeeded "$release"
same "--ref moves it" adopted . --ref main
went succeeded "$newer"
same "to an unknown ref it does not" adopted . --ref nope
went failed "$release"
same "a plain clone of an adopted repo" cloned .
went succeeded "$release"
same "a folder in the way" stray .
went failed ""
same "a dry run" fresh . --dry-run
went succeeded ""
same "a dry run on an adopted repo" adopted . --dry-run --ref main
went succeeded "$release"
same "a dry run on a plain clone" cloned . --dry-run
went succeeded "$release"

# --- what the Go version refuses before it touches the repo ------------------------------------------
git init -q "$TMP/untouched"
for bad in "--nonsense" "--target /tmp" "stray"; do
  # shellcheck disable=SC2086 # two words on purpose
  (cd "$TMP/untouched" && "$TMP/mastergauge" adopt $bad) >/dev/null 2>&1
  assert_eq "adopt $bad is refused and writes nothing" "2 1" "$? $(find "$TMP/untouched" -maxdepth 1 -mindepth 1 | wc -l | tr -d ' ')"
done
(cd "$TMP/untouched" && "$TMP/mastergauge" adopt --url "$TMP/untagged-clone") >"$TMP/log" 2>&1
assert_contains "a remote with no tags: it says so" "no tags at all" "$(cat "$TMP/log")"
assert_contains "and that the ref was the default" "It is the default" "$(cat "$TMP/log")"
mkdir "$TMP/plain"
(cd "$TMP/plain" && "$TMP/mastergauge" adopt) >/dev/null 2>&1
assert_eq "outside a git repo it is refused" "2" "$?"
(cd "$TMP/kit" && "$TMP/mastergauge" adopt) >"$TMP/log" 2>&1
assert_eq "and in the kit itself" "2" "$?"
assert_contains "saying so" "the mastergauge kit itself" "$(cat "$TMP/log")"

ts_report
