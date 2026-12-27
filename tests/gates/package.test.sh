#!/usr/bin/env bash
# Gate: what npm and the Claude plugin directory receive. Both get package.json's `files`, npm with the
# binaries scripts/build-binaries.sh makes and the plugin without, so a file
# the kit needs at run time but the list leaves out breaks every install while the repo stays green.
set -uo pipefail

DIR="$(cd -P "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091 # resolved relative to this file at runtime
. "$DIR/../lib/assert.sh"
KIT="$(cd -P "$DIR/../.." && pwd)"

for f in package.json .claude-plugin/plugin.json plugin.json gemini-extension.json; do
  assert_eq "$f carries the kit's version" "$(cat "$KIT/VERSION")" "$(jq -r .version "$KIT/$f")"
done
assert_eq "every manifest describes it alike" "1" \
  "$(jq -r '.description, (.plugins[0].description // empty)' "$KIT"/{package,plugin,gemini-extension}.json "$KIT"/.claude-plugin/{plugin,marketplace}.json | sort -u | wc -l | tr -d ' ')"
# shellcheck disable=SC2016 # a literal ${...} to look for
assert_eq "hook commands use no variable but the plugin root" "" \
  "$(grep -oE '\$\{[A-Z_]+\}' "$KIT/hooks/hooks.json" | grep -vF '${CLAUDE_PLUGIN_ROOT}')"

if ! command -v npm >/dev/null 2>&1; then
  ts_skip "package contents" "npm not available"
  ts_report
  exit 0
fi
if ! command -v go >/dev/null 2>&1; then
  ts_skip "package contents" "go not available, and npm pack builds the binaries"
  ts_report
  exit 0
fi
TMP="$(cd -P "$(mktemp -d)" && pwd)"
trap 'rm -rf "$TMP"' EXIT
export npm_config_cache="$TMP/cache" npm_config_update_notifier=false
# A copy, because packing writes prebuilt/ and the plugin branch writes git objects.
mkdir "$TMP/src"
(cd "$KIT" && git ls-files -z -co --exclude-standard | tar -cf - --null -T -) | tar -xf - -C "$TMP/src"
(cd "$TMP/src" && npm pack --silent --pack-destination "$TMP" >/dev/null 2>"$TMP/pack.log")
tar -xzf "$TMP"/mastergauge-*.tgz -C "$TMP"
P="$TMP/package"

assert_eq "the package has both commands for four platforms, and their checksums" "9" "$(find "$P/prebuilt" -type f | wc -l | tr -d ' ')"
git init -q "$TMP/src"
commit="$(cd "$TMP/src" && bash scripts/build-plugin-branch.sh "$TMP/none")"
git -C "$TMP/src" ls-tree -r -l "$commit" >"$TMP/plugin.tree"
assert_eq "the plugin fits its directory's limits (512 files, 256 KiB each)" "yes 0" \
  "$([ "$(wc -l <"$TMP/plugin.tree")" -le 512 ] && echo yes) $(awk '$4 >= 262144' "$TMP/plugin.tree" | wc -l | tr -d ' ')"
assert_eq "and is the package without its binaries" "" "$(cd "$P" && find . -type f -not -path './prebuilt/*' | sed 's|^\./||' | LC_ALL=C sort | diff - <(cut -f2 "$TMP/plugin.tree" | LC_ALL=C sort))"
missing=""
for f in $(cd "$KIT" && git ls-files -co --exclude-standard skills standards templates hooks); do
  [ -e "$P/$f" ] || missing="$missing $f"
done
assert_eq "npm drops none of the skills, standards, templates or hooks" "" "$missing"

assert_eq "the listing's icon is in the package" "yes" "$([ -f "$P/$(jq -r .icon "$P/.claude-plugin/plugin.json")" ] && echo yes)"
bash "$KIT/scripts/build-gemini-extension.sh" "$TMP/gemini.tar.gz"
gemini="$(tar -tzf "$TMP/gemini.tar.gz")"
assert_contains "the Gemini extension has its manifest at the root" $'\ngemini-extension.json\n' $'\n'"$gemini"$'\n'
assert_eq "and every skill" "$(find "$KIT/skills" -name SKILL.md | wc -l | tr -d ' ')" "$(grep -c '/SKILL\.md$' <<<"$gemini")"
assert_eq "but none of the agents and hooks, which Gemini cannot load" "" "$(grep -E '^(agents|hooks)/' <<<"$gemini")"

# awesome-copilot's linter rejects such a link, and it is dead where only the skill was installed.
assert_eq "no skill links to a file outside its folder" "" "$(grep -rnF '](../' "$KIT/skills" --include=SKILL.md)"

mkdir "$TMP/a" "$TMP/b"
echo '{}' | tee "$TMP/a/package.json" >"$TMP/b/package.json"
bash "$KIT/scripts/init.sh" --target "$TMP/a" --with-hooks >/dev/null 2>&1
bash "$P/scripts/init.sh" --target "$TMP/b" --with-hooks >/dev/null 2>&1
assert_eq "control: init placed files" "yes" "$([ -f "$TMP/a/.claude/hooks/guard-bash.sh" ] && echo yes)"
# The Go guard is compared by what it does, below: one is built here and one comes with the package.
assert_eq "init from the package places what init from the repo does" "" "$(diff -r -x bin "$TMP/a" "$TMP/b" 2>&1)"
sed -i.bak -E 's/(uses: [^@ ]+)@[^ ]+/\1@1111111111111111111111111111111111111111/' "$TMP/b/.github/workflows/ci.yml" # pinact run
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
rm -rf "${TMP:?}/kit/prebuilt" # git carries no binaries
git -C "$TMP/kit" add -A -f
git -C "$TMP/kit" commit -q -m kit
git -C "$TMP/kit" tag "v$(cat "$KIT/VERSION")"
git init -q "$TMP/adopter"
(cd "$TMP/adopter" && "$TMP/mastergauge" adopt --url "$TMP/kit" --with-hooks) >/dev/null 2>&1
assert_eq "adopt pins the package's own version and runs init" "0 yes" "$? $([ -f "$TMP/adopter/.mastergauge.toml" ] && echo yes)"

# --- the binaries, on this machine's platform and with no Go on PATH --------------------------------
# A folder of links to every system tool but Go, since some machines keep Go in /usr/bin beside them.
mkdir "$TMP/path"
for tool in /usr/bin/* /bin/*; do
  case "$tool" in */go) ;; *) ln -s "$tool" "$TMP/path/" 2>/dev/null ;; esac
done
ln -sf "$(command -v jq)" "$TMP/path/jq"
git init -q "$TMP/nogo"
(cd "$TMP/nogo" && PATH="$TMP/path" "$TMP/mastergauge" adopt --url "$TMP/kit" --with-hooks) >"$TMP/log" 2>&1
assert_contains "without Go, adopt places the prebuilt guard" "mastergauge-hook (prebuilt)" "$(cat "$TMP/log")"
H="$TMP/nogo/.claude/hooks"
assert_eq "it runs here and is this version" "$(cat "$KIT/VERSION")" "$("$H/bin/mastergauge-hook" --version 2>&1)"
# shellcheck disable=SC1003,SC2016 # the flag in ANSI-C quoting, which only the Go guard decodes
sneaky='git push $'"'"'\x2d\x2dfor''ce'"'"' origin main'
assert_contains "the installed hook answers from it" '"deny"' \
  "$(jq -nc --arg c "$sneaky" '{tool_input: {command: $c}}' | PATH="$TMP/path" bash "$H/guard-bash.sh")"
rm "$H/bin/mastergauge-hook"
(cd "$TMP/nogo" && PATH="$TMP/path" "$TMP/mastergauge" init --with-hooks) >"$TMP/log" 2>&1
assert_eq "init runs from the package and puts a missing guard back" "$(cat "$KIT/VERSION")" "$("$H/bin/mastergauge-hook" --version 2>&1)"
assert_contains "check-sync runs from the package and finds the vendored kit" "up to date" "$(cd "$TMP/nogo" && "$TMP/mastergauge" check-sync 2>&1)"
echo '[x](gone.md)' >"$TMP/a/README.md"
"$TMP/mastergauge" check-links "$TMP/a" >/dev/null 2>&1
assert_eq "check-links runs from the package" "1" "$?"
echo 9.9.9 >"$TMP/nogo/.mastergauge/VERSION"
assert_contains "a binary of another version is not used" "using the bash guards" \
  "$(cd "$TMP/nogo" && PATH="$TMP/path" MASTERGAUGE_PREBUILT="$P/prebuilt" bash .mastergauge/scripts/init.sh --with-hooks 2>&1)"

ts_report
