#!/usr/bin/env bash
# build-gemini-extension <file.tar.gz> — pack the Gemini CLI extension: the skills and the standards they
# point to. The release attaches it, and `gemini extensions install` takes a release's only asset over the
# repo itself. From the repo Gemini would also load agents/ and hooks/, which are written for Claude Code:
# it reports an error for each agent on every start.
set -euo pipefail
out="${1:?usage: build-gemini-extension.sh <file.tar.gz>}"
case "$out" in /*) ;; *) out="$PWD/$out" ;; esac
cd "$(dirname "${BASH_SOURCE[0]}")/.."
tar -czf "$out" gemini-extension.json LICENSE VERSION skills standards
