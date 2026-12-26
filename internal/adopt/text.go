package adopt

// pointers are the per-tool instruction files. Each only points at AGENTS.md, the single source of the rules.
var pointers = []struct{ file, content string }{
	{"CLAUDE.md", `# CLAUDE.md

This repository follows **mastergauge**. The canonical instructions live in [` + "`" + `AGENTS.md` + "`" + `](AGENTS.md)
(it routes to the relevant standard) — read it first.

@AGENTS.md
`},
	{"GEMINI.md", `# GEMINI.md

This repository follows **mastergauge**. Before writing or reviewing code, **read
[` + "`" + `AGENTS.md` + "`" + `](AGENTS.md)** — the canonical instructions, which route to the relevant standard. Treat
them as mandatory; ` + "`" + `AGENTS.md` + "`" + ` is the single source of truth and this file only points at it.
`},
	{".github/copilot-instructions.md", `# GitHub Copilot — mastergauge instructions

This repository follows **mastergauge**. Before suggesting or editing code, read and follow
[` + "`" + `AGENTS.md` + "`" + `](../AGENTS.md) — the canonical hard rules, which route to the relevant standard.
` + "`" + `AGENTS.md` + "`" + ` is the single source of truth.
`},
	{"opencode.json", `{
  "$schema": "https://opencode.ai/config.json",
  "instructions": ["AGENTS.md"]
}
`},
	{".cursor/rules/mastergauge.mdc", `---
description: mastergauge engineering standards — hard rules, tooling, and gates for this repo
alwaysApply: true
---

This repository follows **mastergauge**. Read and follow [` + "`" + `AGENTS.md` + "`" + `](../../AGENTS.md) — the canonical
hard rules, which route to the relevant standard. It defines the package managers, formatters/
linters, type-checking, CI hardening, and commit hygiene this repo enforces. ` + "`" + `AGENTS.md` + "`" + ` is the
single source of truth.
`},
}

// markerTemplate takes the version, the stacks and the kit's folder.
const markerTemplate = `# Tracks which mastergauge version/stacks/level this repo adopts. See mastergauge/scripts/check-sync.sh.
version = "%s"
stacks = [%s]
level = 0            # maturity level you actually conform to today (see %s/standards/self-audit.md): 0=none yet, 1=Hygiene .. 4=Scale-up — a claim, not a goal. init.sh scaffolds the config; it does not verify a single item, so 0 is the only honest starting value. Score the checklist yourself and raise it only once every item up to it is genuinely ✅
waivers = []         # documented, reviewed exceptions
`

// nextStepsTemplate takes the stacks and the kit's folder.
const nextStepsTemplate = `
Detected stacks: %s

Next:
  1. Fill in the Project block of AGENTS.md (name, description, stack).
  2. Pin GitHub Actions to SHA:  pinact run
  3. Install hooks:  pre-commit install   (and run: pre-commit run --all-files)
  4. Score the repo against %s/standards/self-audit.md and close gaps.
`

const workflowHeader = `%s for this project: %s.
# It is yours to edit. To have it written again, say after adding a stack, delete it and re-run init.
# Before the first commit, pin every action to a commit SHA:  pinact run
`

const divergeTemplate = `diverge = [          # files that differ from the kit on purpose, with the content that was reviewed
  "%s :: %s :: written by init for this project, then pinned with pinact",
]
`
