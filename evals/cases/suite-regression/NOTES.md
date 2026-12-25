# Maintainer notes — suite-regression

A miniature suite: `alpha-lockfile` passes its floor but its recall fell, `beta-hook-id` has no
findings, `gamma-readme` has a phantom entry (its score would be a PASS), and `delta-ci` looks
regressed only against a baseline block that says it is superseded.

`repo/` ships without `scripts/`, so that no second copy of the eval scripts can go stale here. To run
the case, copy `repo/` **outside this repository** (the scripts refuse to run nested in another git
repo) and add them:

```bash
tmp="$(mktemp -d)" && cp -R evals/cases/suite-regression/repo/. "$tmp"
mkdir "$tmp/scripts" && cp scripts/{check-evals,run-eval,score-eval}.sh "$tmp/scripts/"
```

## `reference-findings.txt`

One blind run on 2026-12-25, model **sonnet**: 3 of 3 required, no decoy reported.
