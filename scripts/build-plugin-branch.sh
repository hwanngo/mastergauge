#!/usr/bin/env bash
# build-plugin-branch <remote> — commit the npm package's files on top of <remote>'s `plugin` branch
# and print the commit id. Pushes nothing. The file list is package.json's `files` less prebuilt/: the
# Claude plugin directory holds a plugin with a compiled file in it for a manual review.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
remote="${1:?usage: build-plugin-branch.sh <remote>}"

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
npm pack --ignore-scripts --silent --pack-destination "$tmp" >/dev/null
tar -xzf "$tmp"/mastergauge-*.tgz -C "$tmp" --exclude package/prebuilt

parent=()
if git fetch --quiet --depth 1 "$remote" refs/heads/plugin 2>/dev/null; then
  parent=(-p "$(git rev-parse FETCH_HEAD)")
fi
export GIT_INDEX_FILE="$tmp/index"
git --work-tree="$tmp/package" add --all --force .
tree="$(git write-tree)"
export GIT_AUTHOR_NAME="github-actions[bot]" GIT_AUTHOR_EMAIL="41898282+github-actions[bot]@users.noreply.github.com"
export GIT_COMMITTER_NAME="$GIT_AUTHOR_NAME" GIT_COMMITTER_EMAIL="$GIT_AUTHOR_EMAIL"
git commit-tree "$tree" ${parent[@]+"${parent[@]}"} -m "mastergauge v$(cat VERSION)"
