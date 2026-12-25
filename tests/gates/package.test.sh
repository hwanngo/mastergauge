#!/usr/bin/env bash
# Gate: what npm and the Claude plugin directory receive. Both get package.json's `files`, so a file
# the kit needs at run time but the list leaves out breaks every install while the repo stays green.
set -uo pipefail

DIR="$(cd -P "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091 # resolved relative to this file at runtime
. "$DIR/../lib/assert.sh"
KIT="$(cd -P "$DIR/../.." && pwd)"

assert_eq "package.json carries the kit's version" "$(cat "$KIT/VERSION")" "$(jq -r .version "$KIT/package.json")"
assert_eq "package.json, plugin.json and marketplace.json describe it alike" "1" \
  "$(jq -r '.description, (.plugins[0].description // empty)' "$KIT/package.json" "$KIT"/.claude-plugin/{plugin,marketplace}.json | sort -u | wc -l | tr -d ' ')"
# shellcheck disable=SC2016 # a literal ${...} to look for
assert_eq "hook commands use no variable but the plugin root" "" \
  "$(grep -oE '\$\{[A-Z_]+\}' "$KIT/hooks/hooks.json" | grep -vF '${CLAUDE_PLUGIN_ROOT}')"

if ! command -v npm >/dev/null 2>&1; then
  ts_skip "package contents" "npm not available"
  ts_report
  exit 0
fi
TMP="$(cd -P "$(mktemp -d)" && pwd)"
trap 'rm -rf "$TMP"' EXIT
export npm_config_cache="$TMP/cache" npm_config_update_notifier=false
(cd "$KIT" && npm pack --silent --pack-destination "$TMP" >/dev/null 2>&1)
tar -xzf "$TMP"/mastergauge-*.tgz -C "$TMP"
P="$TMP/package"

assert_eq "the package fits the plugin directory's limits (512 files, 256 KiB each)" "yes 0" \
  "$([ "$(find "$P" -type f | wc -l)" -le 512 ] && echo yes) $(find "$P" -type f -size +255k | wc -l | tr -d ' ')"
missing=""
for f in $(cd "$KIT" && git ls-files -co --exclude-standard skills standards templates hooks); do
  [ -e "$P/$f" ] || missing="$missing $f"
done
assert_eq "npm drops none of the skills, standards, templates or hooks" "" "$missing"

mkdir "$TMP/a" "$TMP/b"
echo '{}' | tee "$TMP/a/package.json" >"$TMP/b/package.json"
bash "$KIT/scripts/init.sh" --target "$TMP/a" --with-hooks >/dev/null 2>&1
bash "$P/scripts/init.sh" --target "$TMP/b" --with-hooks >/dev/null 2>&1
assert_eq "control: init placed files" "yes" "$([ -f "$TMP/a/.claude/hooks/guard-bash.sh" ] && echo yes)"
# The Go guards are the one difference: the package does not carry their source.
assert_eq "init from the package places what init from the repo does" "" "$(diff -r -x bin "$TMP/a" "$TMP/b" 2>&1)"
bash "$P/scripts/check-sync.sh" --target "$TMP/b" >/dev/null 2>&1
assert_eq "check-sync runs from the package" "0" "$?"

ln -s "$P/scripts/cli.sh" "$TMP/mastergauge"
assert_eq "the command works through npm's symlink" "$(cat "$KIT/VERSION")" "$("$TMP/mastergauge" --version)"
"$TMP/mastergauge" nope >/dev/null 2>&1
assert_eq "an unknown command fails" "2" "$?"
# `adopt` with a local kit in place of GitHub; the caller's --url wins over the built-in one.
export GIT_CONFIG_GLOBAL="$TMP/gitconfig"
git config --file "$GIT_CONFIG_GLOBAL" protocol.file.allow always
git config --file "$GIT_CONFIG_GLOBAL" user.email "mastergauge-test@example.invalid"
git config --file "$GIT_CONFIG_GLOBAL" user.name "mastergauge test"
git init -q "$TMP/kit"
cp -R "$P/." "$TMP/kit/"
git -C "$TMP/kit" add -A -f
git -C "$TMP/kit" commit -q -m kit
git -C "$TMP/kit" tag "v$(cat "$KIT/VERSION")"
git init -q "$TMP/adopter"
(cd "$TMP/adopter" && "$TMP/mastergauge" adopt --url "$TMP/kit" --with-hooks) >/dev/null 2>&1
assert_eq "adopt pins the package's own version and runs init" "0 yes" "$? $([ -f "$TMP/adopter/.mastergauge.toml" ] && echo yes)"

ts_report
