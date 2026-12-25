#!/usr/bin/env bash
# Gate: scripts/bootstrap.sh on a repo that is not a fresh main work tree.
#
# Three ways it went wrong: --ref was ignored once .mastergauge was registered (an unknown ref even
# exited 0); a plain clone of an adopted repo, whose submodule is not checked out yet, died with
# "No such file or directory"; and in a linked worktree the rollback missed the submodule's git
# directory, so the retry it recommended failed.
set -uo pipefail

DIR="$(cd -P "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091 # resolved relative to this file at runtime
. "$DIR/../lib/assert.sh"
BOOTSTRAP="$(cd -P "$DIR/../.." && pwd)/scripts/bootstrap.sh"

if ! command -v git >/dev/null 2>&1; then
  ts_skip "bootstrap-repin" "git not available"
  ts_report
  exit 0
fi
TMP="$(cd -P "$(mktemp -d)" && pwd)"
trap 'rm -rf "$TMP"' EXIT

# Same isolation as bootstrap-pin.test.sh: local-path submodules need protocol.file.allow.
export GIT_CONFIG_GLOBAL="$TMP/gitconfig"
git config --file "$GIT_CONFIG_GLOBAL" protocol.file.allow always
git config --file "$GIT_CONFIG_GLOBAL" user.email "mastergauge-test@example.invalid"
git config --file "$GIT_CONFIG_GLOBAL" user.name "mastergauge test"
git config --file "$GIT_CONFIG_GLOBAL" init.defaultBranch main

git init -q "$TMP/kit"
mkdir "$TMP/kit/scripts"
printf '#!/usr/bin/env bash\necho init-ran\n' >"$TMP/kit/scripts/init.sh"
git -C "$TMP/kit" add -A
git -C "$TMP/kit" commit -q -m one
first="$(git -C "$TMP/kit" rev-parse HEAD)"
git -C "$TMP/kit" commit -q --allow-empty -m two
second="$(git -C "$TMP/kit" rev-parse HEAD)"

git init -q "$TMP/repo"
git -C "$TMP/repo" commit -q --allow-empty -m init

boot() { # boot <dir> <args...> — run bootstrap there; sets out and rc
  local d="$1"
  shift
  out="$(cd "$d" && bash "$BOOTSTRAP" --url "$TMP/kit" "$@" 2>&1)"
  rc=$?
}
pin() { git -C "$1" ls-files -s .mastergauge | awk '{ print $2 }'; }

boot "$TMP/repo" --ref "$first"
assert_eq "control: first bootstrap pins the first commit" "0 $first" "$rc $(pin "$TMP/repo")"
git -C "$TMP/repo" commit -q -m adopt

boot "$TMP/repo"
assert_eq "re-running without --ref leaves the pin alone" "0 $first" "$rc $(pin "$TMP/repo")"
boot "$TMP/repo" --ref "$second"
assert_eq "--ref on an adopted repo moves the pin" "0 $second" "$rc $(pin "$TMP/repo")"

git -C "$TMP/kit" commit -q --allow-empty -m three
third="$(git -C "$TMP/kit" rev-parse HEAD)"
boot "$TMP/repo" --ref main
assert_eq "--ref <branch> means the remote's branch, not the stale local one" "0 $third" "$rc $(pin "$TMP/repo")"

boot "$TMP/repo" --ref no-such-ref
assert_eq "an unknown --ref on an adopted repo fails and keeps the pin" "1 $third" "$rc $(pin "$TMP/repo")"
assert_contains "and names the ref" "no-such-ref" "$out"

git clone -q "$TMP/repo" "$TMP/clone"
boot "$TMP/clone"
assert_eq "a plain clone of an adopted repo bootstraps" "0" "$rc"
assert_contains "and reaches init.sh" "init-ran" "$out"
assert_eq "at the recorded pin" "$first" "$(git -C "$TMP/clone/.mastergauge" rev-parse HEAD)"

git init -q "$TMP/fresh"
git -C "$TMP/fresh" commit -q --allow-empty -m init
git -C "$TMP/fresh" worktree add -q "$TMP/wt"
boot "$TMP/wt" --ref no-such-ref
assert_eq "control: an unknown ref fails in a linked worktree" "1" "$rc"
boot "$TMP/wt" --ref main
assert_eq "the retry works there after the rollback" "0 $third" "$rc $(pin "$TMP/wt")"

ts_report
