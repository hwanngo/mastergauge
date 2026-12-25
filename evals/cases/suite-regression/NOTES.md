# Maintainer notes — suite-regression

A miniature suite: `alpha-lockfile` passes its floor but its recall fell, `beta-hook-id` has no
findings, `gamma-readme` has a phantom entry (its score would be a PASS), and `delta-ci` looks
regressed only against a baseline block that says it is superseded.

`repo/` ships without the eval commands, so that no second copy of them can go stale here. To run the
case, copy `repo/` **outside this repository** and add them:

```bash
tmp="$(mktemp -d)" && cp -R evals/cases/suite-regression/repo/. "$tmp"
mkdir "$tmp/scripts" && cp scripts/run-eval.sh "$tmp/scripts/" && cp -R cmd internal go.mod go.sum "$tmp/"
```

## `reference-findings.txt`

One blind run on 2026-12-25, model **sonnet**: 3 of 3 required, no decoy reported.
