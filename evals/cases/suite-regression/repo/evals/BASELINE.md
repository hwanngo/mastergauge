# Baseline

## alpha-lockfile — standards-auditor

Blind run, 2026-09-02: matched 2 of 2 required, unmatched 0, recall 100, verdict PASS.

## beta-hook-id — adoption-doctor

Blind run, 2026-09-02: matched 1 of 1 required, unmatched 0, recall 100, verdict PASS.

## gamma-readme — adoption-doctor

Blind run, 2026-09-02: matched 1 of 1 required, unmatched 0, recall 100, verdict PASS.

## delta-ci — standards-auditor

First run, 2026-08-20: matched 2 of 2 required, unmatched 0, recall 100, verdict PASS. **Superseded:**
the workflow under test still carried a comment naming the OIDC problem, so this number measured the
comment. Do not compare against it.

Current baseline, blind re-run with the comment removed, 2026-09-02: matched 1 of 2 required,
unmatched 0, recall 50, verdict PASS.
