#!/usr/bin/env bash
# mastergauge — the command the npm package installs.
#   usage: pnpm dlx mastergauge adopt [--with-hooks] [--dry-run] [--force] [--ref <ref>]
#            Run inside the git repo that should follow the standards. Vendors the kit at
#            .mastergauge/, pinned to this package's version, then applies it with your flags.
#          pnpm dlx mastergauge init [--with-hooks] [--with-skills] [--skill NAME] [--dry-run] [--force]
#            Apply the kit again, from the one the repo already vendors.
#          pnpm dlx mastergauge check-sync [--target DIR] [--print-diverge FILE]
#            Does the repo still match the kit it adopted?
#          pnpm dlx mastergauge check-links [dir]
#            Do the repo's Markdown links resolve? Any repo, adopted or not.
#          pnpm dlx mastergauge check-skills | check-agents | check-standards | check-skill-quality | skill-catalog
#            For a repo with skills, agents or standards of its own: do they follow the kit's format?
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

export MASTERGAUGE_PREBUILT="$KIT/prebuilt" # the vendored kit has no binaries, this package does

bin="$KIT/prebuilt/mastergauge-$(uname -s | tr '[:upper:]' '[:lower:]')-$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')"

case "${1:-}" in
adopt)
  shift
  if [ -x "$bin" ]; then exec "$bin" adopt "$@"; fi
  # An npm package has no git remote to derive the URL from; one passed by the caller still wins.
  exec bash "$KIT/scripts/bootstrap.sh" --url https://github.com/hwanngo/mastergauge.git "$@"
  ;;
init | check-sync | check-links | check-skills | check-agents | check-standards | check-skill-quality | skill-catalog)
  if [ ! -x "$bin" ]; then
    echo "mastergauge: no build of $1 for $(uname -sm)" >&2
    exit 2
  fi
  exec "$bin" "$@"
  ;;
--version) cat "$KIT/VERSION" ;;
"" | -h | --help | help) sed -n '2,15p' "$self" | sed 's/^# \{0,1\}//' ;;
*)
  echo "mastergauge: unknown command '$1' (try: mastergauge --help)" >&2
  exit 2
  ;;
esac
