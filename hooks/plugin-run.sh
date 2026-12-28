#!/usr/bin/env bash
# plugin-run <hook.sh> — run one of the hooks beside this file, but only in a repo that adopted
# mastergauge (.mastergauge.toml at its root). hooks.json calls every hook through here, so enabling
# the plugin for yourself leaves your other projects alone. The check lives in a script because the
# Claude plugin directory accepts no variable but ${CLAUDE_PLUGIN_ROOT} in a hook command.
set -uo pipefail
[ -f "${CLAUDE_PROJECT_DIR:-}/.mastergauge.toml" ] || exit 0
exec "$(dirname "${BASH_SOURCE[0]}")/$1"
