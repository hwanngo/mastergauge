#!/usr/bin/env bash
# mastergauge — the command the npm package installs.
#   usage: pnpm dlx mastergauge adopt [--with-hooks] [--dry-run] [--force] [--ref <ref>]
#            Run inside the git repo that should follow the standards. Vendors the kit at
#            .mastergauge/, pinned to this package's version, then runs init.sh with your flags.
#          pnpm dlx mastergauge --version
set -euo pipefail

# npm installs the command as a symlink, so follow it to find the package.
self="${BASH_SOURCE[0]}"
while [ -L "$self" ]; do
  link="$(readlink "$self")"
  case "$link" in
  /*) self="$link" ;;
  *) self="$(dirname "$self")/$link" ;;
  esac
done
KIT="$(cd -P "$(dirname "$self")/.." && pwd)"

case "${1:-}" in
adopt)
  shift
  # An npm package has no git remote to derive the URL from; one passed by the caller still wins.
  exec bash "$KIT/scripts/bootstrap.sh" --url https://github.com/hwanngo/mastergauge.git "$@"
  ;;
--version) cat "$KIT/VERSION" ;;
"" | -h | --help | help) sed -n '2,7p' "$self" | sed 's/^# \{0,1\}//' ;;
*)
  echo "mastergauge: unknown command '$1' (try: mastergauge --help)" >&2
  exit 2
  ;;
esac
