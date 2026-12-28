![mastergauge logo](assets/logo.svg)

# mastergauge

[![CI](https://github.com/hwanngo/mastergauge/actions/workflows/ci.yml/badge.svg)](https://github.com/hwanngo/mastergauge/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

**Opinionated, tool-agnostic engineering standards** for shipping production-grade software —
the conventions, tooling choices, and guardrails a senior engineer would set up on day one,
distilled into copy-pasteable docs, AI-agent skills, and ready-to-use config templates.

It is designed to be **dropped into any repository** as the shared source of truth for both
humans and AI coding agents.

---

## Why this exists

Every new project re-litigates the same decisions: which package manager, which formatter, how
to structure CI, how to keep secrets out of git, how to harden a container. mastergauge answers them
once — decisively, with current (2024–2026) best practice and the rationale — so each repo starts
from a known-good baseline instead of drift.

### Principles

- **Opinionated, not a menu.** One recommended tool per job (uv, Biome, ruff, golangci-lint,
  OpenTofu…), with the escape hatch documented.
- **Enforced, not aspirational.** Every standard maps to a CI gate or a pre-commit hook.
- **Current and sourced.** Reflects 2025-era reality — SHA-pinned Actions, distroless runtimes,
  dependency cooldowns — not cargo-culted advice.
- **Scales down and up.** Items that only matter at production scale are tagged _(scale-up)_.

## What's inside

| Path | Contents |
|---|---|
| [`standards/`](standards/README.md) | The standards themselves — one doc per stack/area |
| [`skills/`](skills/README.md) | AI-agent skill wrappers ([Agent Skills](https://agentskills.io) spec) that surface the right standard at the right time |
| [`templates/`](templates/) | Config files `init.sh` copies in, each under its conventional destination name — the template is stored undotted: `templates/golangci.yml` → `.golangci.yml`, `templates/gitignore` → `.gitignore`, `templates/pre-commit-config.yaml` → `.pre-commit-config.yaml`, `templates/nvmrc` → `.nvmrc`; `biome.json` and `justfile` keep their name. ruff is configured by merging `templates/pyproject-snippet.toml`, not by a file of its own. The CI workflow is put together for each project: [see below](#the-ci-workflow) |
| [`hooks/`](hooks/README.md) | Opt-in Claude Code agent hooks that enforce the standards at runtime (`init.sh --with-hooks`) |
| [`scripts/`](scripts/README.md) | `bootstrap.sh`/`init.sh` (adopt) and `check-sync.sh` (the drift gate an adopter runs), plus the scripts that release the kit. The gates that check the kit itself are Go commands, listed there too |
| [`docs/`](docs/adr/0001-go-for-blocking-agent-hooks.md) | ADRs, plus the Go hook port's [design](docs/blocking-hooks-go-design.md), [plan](docs/blocking-hooks-go-plan.md) and [measured decision differential](docs/blocking-hooks-go-phase1-flips.md) — the ledger to read before trusting `cmd/mastergauge-hook` in place of the bash guards |
| [`AGENTS.md`](AGENTS.md) | Tool-agnostic instructions any AI agent reads first |

### Standards index

Full index with one-line descriptions: **[standards/README.md](standards/README.md)**. By domain:

- **[`languages/`](standards/languages/)** — [python](standards/languages/python.md) ·
  [typescript](standards/languages/typescript.md) · [golang](standards/languages/golang.md) ·
  [rust](standards/languages/rust.md) · [java-kotlin](standards/languages/java-kotlin.md) ·
  [csharp](standards/languages/csharp.md) · [swift](standards/languages/swift.md) ·
  [php](standards/languages/php.md) · [ruby](standards/languages/ruby.md) ·
  [elixir](standards/languages/elixir.md) · [zig](standards/languages/zig.md) ·
  [solidity](standards/languages/solidity.md) · [shell](standards/languages/shell.md)
- **[`frameworks/`](standards/frameworks/)** — [react](standards/frameworks/react.md) ·
  [next](standards/frameworks/next.md) · [nuxt](standards/frameworks/nuxt.md) ·
  [svelte](standards/frameworks/svelte.md) · [vue](standards/frameworks/vue.md) ·
  [angular](standards/frameworks/angular.md) · [solid](standards/frameworks/solid.md) ·
  [astro](standards/frameworks/astro.md) · [fastapi](standards/frameworks/fastapi.md) ·
  [litestar](standards/frameworks/litestar.md) · [django](standards/frameworks/django.md) ·
  [gin](standards/frameworks/gin.md) · [node-backend](standards/frameworks/node-backend.md) ·
  [spring-boot](standards/frameworks/spring-boot.md) · [aspnet-core](standards/frameworks/aspnet-core.md) ·
  [rails](standards/frameworks/rails.md) · [laravel](standards/frameworks/laravel.md) ·
  [phoenix](standards/frameworks/phoenix.md) · [axum](standards/frameworks/axum.md) ·
  [react-native](standards/frameworks/react-native.md) · [flutter](standards/frameworks/flutter.md) ·
  [swiftui](standards/frameworks/swiftui.md) · [jetpack-compose](standards/frameworks/jetpack-compose.md)
- **[`platform/`](standards/platform/)** — [docker](standards/platform/docker.md) ·
  [devops](standards/platform/devops.md) · [ci-cd](standards/platform/ci-cd.md) ·
  [database](standards/platform/database.md) · [observability](standards/platform/observability.md) ·
  [terraform](standards/platform/terraform.md) · [kubernetes](standards/platform/kubernetes.md) ·
  [monorepo](standards/platform/monorepo.md) · [caching](standards/platform/caching.md) ·
  [data-engineering](standards/platform/data-engineering.md) · [search](standards/platform/search.md)
- **[`practices/`](standards/practices/)** — [security](standards/practices/security.md) ·
  [app-security](standards/practices/app-security.md) · [dependencies](standards/practices/dependencies.md) ·
  [testing-strategy](standards/practices/testing-strategy.md) · [code-review](standards/practices/code-review.md) ·
  [code-quality](standards/practices/code-quality.md) · [data-privacy](standards/practices/data-privacy.md) · [collaboration](standards/practices/collaboration.md) ·
  [git-workflow](standards/practices/git-workflow.md) · [performance](standards/practices/performance.md) ·
  [accessibility](standards/practices/accessibility.md) · [documentation](standards/practices/documentation.md) ·
  [ai-engineering](standards/practices/ai-engineering.md)
- **[`design/`](standards/design/)** — [architecture](standards/design/architecture.md) ·
  [api-design](standards/design/api-design.md) · [resilience](standards/design/resilience.md) ·
  [event-driven](standards/design/event-driven.md) · [graphql](standards/design/graphql.md) ·
  [grpc](standards/design/grpc.md) · [mcp](standards/design/mcp.md)
- **[self-audit](standards/self-audit.md)** — checklist + maturity model (L1–L4)

## Adopting it in a repo

**One command**, from inside the target repo. It vendors the kit as a **pinned submodule** and runs
`init.sh`, which detects your stack, generates the per-tool pointer files
(Claude/Gemini/Cursor/Copilot/opencode), drops the matching templates, writes a CI workflow for the
project, and leaves a `.mastergauge.toml` marker. Nothing to copy by hand:

```bash
cd my-repo
pnpm dlx mastergauge adopt --with-hooks      # or: npx mastergauge adopt --with-hooks
```

Without Node, clone the kit once and run its script, which does the same:

```bash
git clone https://github.com/hwanngo/mastergauge ~/mastergauge
cd my-repo
~/mastergauge/scripts/bootstrap.sh --ref "$(git -C ~/mastergauge describe --tags --abbrev=0)" --with-hooks
```

`--dry-run` previews and `--force` overwrites. `adopt` pins the release tag of the version you run.
`--ref` takes any tag, branch or commit SHA; run again with a new one, it moves the pin.
`--allow-unpinned` vendors the default branch without a pin, which gives up the reproducibility the
submodule model exists for.

Or do it explicitly (same result):

```bash
git submodule add https://github.com/hwanngo/mastergauge .mastergauge
git -C .mastergauge checkout <sha-or-tag>   # pin it; a floating submodule is not a pin
./.mastergauge/scripts/init.sh              # --dry-run to preview; --force to overwrite
```

Then finish the setup:

```bash
$EDITOR AGENTS.md                    # fill in the Project block
pinact run                           # pin the GitHub Actions of the CI that init wrote to commit SHA
pre-commit install && just ci        # install hooks + run the gates
```

Then score the repo against the [self-audit checklist](standards/self-audit.md), set `level` in
`.mastergauge.toml` to the highest [maturity level](standards/self-audit.md#maturity-levels) every
applicable item actually passes at — a conformance claim, not an aspiration — and keep closing gaps
toward the next one. Stay in sync as the
kit evolves with `./.mastergauge/scripts/check-sync.sh` (the CI that `init.sh` writes runs it); read
[`CHANGELOG.md`](CHANGELOG.md) when bumping the pinned version.

### The CI workflow

`init.sh` writes `.github/workflows/ci.yml` with a job for each stack it finds (Python, Node, Go and Rust), in
the folders where the code is. An existing project gets jobs for the package manager it uses: npm, Yarn, Bun,
Poetry, PDM, Pipenv or pip as well as uv and pnpm.

- **You have a `ci.yml` already:** it is not touched, unless you pass `--force`. Declare it as below, or
  `check-sync.sh` reports it as drift.
- **You add a stack later:** re-run `init.sh`, which says when the workflow it wrote has no job for it. Delete
  the file and re-run to have it written again, or add the job by hand.
- **You edit the workflow, or it is written again:** declare it again, after `pinact run`. Only a new action SHA
  needs no declaring.
- **Other stacks** (Java, C#, PHP and so on) have neither a job nor a `just` recipe, so `just ci` fails and names
  the file: add their commands to the workflow and the `justfile`.

To declare it, run `./.mastergauge/scripts/check-sync.sh --print-diverge .github/workflows/ci.yml` and paste
the line it prints into `.mastergauge.toml`, in place of any older one for the file. End it with your reason:

```toml
diverge = [
  ".github/workflows/ci.yml :: <hash> :: <hash> :: also deploys the docs",
]
```

`init.sh` prints what is still yours to do, such as the folders in `.github/dependabot.yml`.

### Which scripts you run

| From your repo | What it does |
|---|---|
| `./.mastergauge/scripts/init.sh` | applies the kit to your repo (idempotent; re-run after bumping the pin) |
| `./.mastergauge/scripts/check-sync.sh` | is your copy still in sync with the pinned kit? The CI that `init.sh` writes runs it; add it to a workflow of your own |
| `just ci` | your repo's own gates, installed by `init.sh` |

The kit's own checks (`mastergauge check-skills`, `check-agents`, `check-standards` and the like) read the
folder you run them in, and are of use to you only if your repo has skills, agents or standards of its own.

### Claude Code: skills, agents and hooks

Pick one of these per repo:

- **Committed to the repo** — `init.sh --with-skills --with-hooks`. Installs the base skills plus the
  ones matching your manifests (`--skill NAME` adds others from the
  [catalog](skills/CATALOG.md)), with their paths pointing at `.mastergauge/standards/`. Everyone who
  clones the repo gets them. To refresh a skill after bumping the pin, delete it and re-run.
- **As a plugin** — all the skills and agents, plus the hooks, which act only in repos with a
  `.mastergauge.toml`:

  ```text
  /plugin install mastergauge --marketplace hwanngo/mastergauge
  ```

  That is every skill in the catalog. Claude Code gives the skill listing 1% of the context and drops
  descriptions past it, so prefer the first option if skills stop triggering.

### Other tools: the skills

- **GitHub Copilot CLI**: `copilot plugin marketplace add hwanngo/mastergauge`, then
  `copilot plugin install mastergauge@mastergauge`.
- **Any agent the [skills CLI](https://github.com/vercel-labs/skills) knows**:
  `pnpm dlx skills add hwanngo/mastergauge`.
- **Gemini CLI**: `gemini extensions install https://github.com/hwanngo/mastergauge`.

The agents and hooks are written for Claude Code. In the other tools, count on the skills only.

## Using mastergauge with other AI tools

mastergauge is built in layers that **degrade gracefully** across tools — the *content* is universal,
and the real enforcement (CI + pre-commit) is tool-agnostic, so whichever assistant writes the code
gets gated the same way.

| Layer | Portable to |
|---|---|
| `standards/*.md` (plain docs) | **any** tool or human |
| [`AGENTS.md`](AGENTS.md) — the entry point | Codex, opencode, Droid, Cursor, Jules, Pi, … |
| `skills/*/SKILL.md` ([Agent Skills](https://agentskills.io) open spec) | Claude, Codex, Cursor, Gemini, Windsurf, Antigravity, Pi (others ignore them) |
| `hooks/` agent hooks (installed into your repo by `init.sh --with-hooks`) | Claude Code only (CI/pre-commit is the tool-agnostic backstop) |
| `.claude-plugin/` (`plugin.json`, `marketplace.json`) — how **this kit** is installed as a Claude Code plugin; it is *not* copied into your repo, and must not be (it names mastergauge, its version and its homepage — in your repo it would declare your repo to be the mastergauge plugin) | Claude Code only |

So every tool finds the rules, **`scripts/init.sh` generates** thin **single-source pointer files**
into your repo (nothing to copy by hand) — each defers to `AGENTS.md`, so no rules are duplicated:
`CLAUDE.md` (`@AGENTS.md` import), `GEMINI.md`, `.github/copilot-instructions.md`,
`.cursor/rules/mastergauge.mdc` (`alwaysApply`), and `opencode.json` (opencode also auto-loads
`AGENTS.md`). The mastergauge repo itself stays clean — it ships only `AGENTS.md`; the per-tool files
are generated at adoption time. Per-tool *scratch/settings* stay gitignored — only the generated,
reviewed rule files are committed in your repo (see
[collaboration.md §4](standards/practices/collaboration.md)).

## Evals

`AGENTS.md` and `hooks/` state and enforce the rules; `agents/` (`standards-auditor`,
`currency-researcher`, `adoption-doctor`, `guardrail-redteam`, `drift-watcher`, `eval-runner`) are
subagents that *act* on them — auditing a repo, checking a claim, diagnosing a broken adoption. An
**eval** is how this kit proves one of those subagents actually finds what it claims to, instead of
trusting a description that sounds right: a small, deliberately broken fixture repo under
`evals/cases/<case-id>/repo/`, plus a catalogued `answer-key.txt` naming exactly which defects a
correct run must surface. See [`evals/README.md`](evals/README.md) for the full format, the score
floors that let a case tolerate honest, uncatalogued thoroughness, and the stated limits (most
importantly: **no case currently plants a decoy, so precision is not measured** — the evals show
these agents do not *miss* things, not that they never *invent* things).

Run one locally with `just eval <case-id>`: it prints the agent, the fixture path, and the scoring
command. Point that agent at `evals/cases/<case-id>/repo/`, save its findings to a file (one per
line), then `just eval <case-id> <findings-file>` to score them against the answer key.

**Evals are not in `just ci`, and never will be by design.** Running an agent against a fixture
means calling a model: not hermetic, not offline, not deterministic — and `tests/run.sh` (what
`just ci` runs) has to stay all three, the same way a unit-test suite can't depend on a live network
call. The deterministic half of the eval system *is* in `just ci`, precisely:
`mastergauge check-evals` runs in `just gates` (it checks each case's shape and phantom-checks its
answer key), and `mastergauge score-eval` runs in `just test` — through
`tests/gates/score-eval.test.sh` and through `tests/gates/reference-findings-replay.test.sh`, which
replays every case's committed `reference-findings.txt` (a frozen, dated, named-model run) against its
answer key. Neither ever touches a model. `.github/workflows/eval.yml` runs the same two things
weekly as a rot-detector — see that file and `evals/README.md` for exactly what a green run there
does and does not prove about the agent itself.

## Non-negotiables (the 60-second version)

- **uv** for Python · **pnpm** for Node · **go modules** for Go in a new project; an existing one keeps its
  package manager. Lockfiles committed; CI installs frozen.
- **ruff** (Python) · **Biome** (TS) · **gofumpt + golangci-lint** (Go) — format + lint, enforced in CI.
- **Latest stable** language, framework and deps in a new project; an existing one keeps what its team uses,
  and upgrades in PRs of their own.
- **Containers**: small current base images (slim/alpine/distroless), multi-stage, non-root, digest-pinned.
- **CI is hardened**: Actions pinned to SHA, least-privilege `permissions:`, secrets scanned, OIDC over static keys.
- **Never commit** secrets, per-developer AI-assistant scratch, or AI planning docs. Generated
  artifacts only when deterministic, marked generated, and CI-gated by regenerate-and-diff
  (e.g. `skills/CATALOG.md`); shared, reviewed rule files like `AGENTS.md` are fine.

## License

[MIT](LICENSE).
