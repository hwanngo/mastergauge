# Shell

- Scripts must run under bash 3.2: that is still the `/bin/bash` macOS ships, so no associative
  arrays, `mapfile`, or `${var,,}`.
- `set -uo pipefail` at the top; `shellcheck` and `shfmt` in CI.
- Past about 100 lines, or once you need a data structure, write it in Python instead.
