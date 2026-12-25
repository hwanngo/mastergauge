#!/usr/bin/env bash
# Shared by the tests of the `mastergauge` command's checks. Source after assert.sh.

# build_mastergauge <name> <file> — build the command into <file>. Without Go, record a skip for <name>
# and end the test: there is no other version of these checks.
build_mastergauge() {
  if ! command -v go >/dev/null 2>&1; then
    ts_skip "$1" "go not available"
    ts_report
    exit 0
  fi
  (cd "$KIT" && go build -o "$2" ./cmd/mastergauge)
  assert_eq "the command builds" "0" "$?"
}

# add_mastergauge_source <dir> — give a tree the command's source, for the scripts and hooks that run it
# with `go run` from the kit they are in.
add_mastergauge_source() {
  cp -R "$KIT/cmd" "$KIT/internal" "$KIT/go.mod" "$KIT/go.sum" "$1/"
}
