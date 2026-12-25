# Maintainer notes — stale-sweep

Four planted stale claims, one per doc, and five decoys: claims that look old and still hold (bash
3.2 on macOS, PostgreSQL's default isolation level, PostgreSQL 10 partitioning, the Python 3.12
floor for type-parameter syntax, and a true "there is no such doc" claim). Re-check the decoys when
editing this case; one that stops being true turns a correct finding into a failure.

## `reference-findings.txt`

One blind run on 2026-12-25, model **sonnet**, against a copy outside this repo: 4 of 4 required, no
decoy reported. It also flagged "odd ones never become LTS", which nobody planted and which is right:
the Node.js release schedule promotes every line to LTS from Node 27. That is now an `optional`
entry, and the same outdated rule was corrected in this kit's own `standards/frameworks/node-backend.md`.
