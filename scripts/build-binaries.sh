#!/usr/bin/env bash
# build-binaries — build the Go commands into prebuilt/ for every platform the npm package serves, as
# <command>-<os>-<arch>, with their SHA256SUMS. npm runs it before packing (`prepack`), so a package
# cannot be made without them. The same commit gives the same bytes on any machine: no cgo, no paths,
# no VCS stamp, and exactly the toolchain go.mod names, which Go itself treats as a minimum.
#   usage: ./scripts/build-binaries.sh
# See standards/languages/shell.md.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

version="$(cat VERSION)"
GOTOOLCHAIN="$(awk '$1 == "toolchain" { print $2 }' go.mod)"
export GOTOOLCHAIN
mkdir -p prebuilt
for platform in darwin-arm64 darwin-amd64 linux-arm64 linux-amd64; do
  for command in mastergauge mastergauge-hook; do
    CGO_ENABLED=0 GOOS="${platform%-*}" GOARCH="${platform#*-}" go build -trimpath -buildvcs=false \
      -ldflags "-s -w -X main.version=$version" -o "prebuilt/$command-$platform" "./cmd/$command"
  done
done
cd prebuilt
if command -v sha256sum >/dev/null 2>&1; then
  sha256sum mastergauge-* >SHA256SUMS
else
  shasum -a 256 mastergauge-* >SHA256SUMS
fi
cat SHA256SUMS >&2
