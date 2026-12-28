# Git, Repo Hygiene & AI-Assistant Standards

How work moves through git: commits, branching, the task runner, repo metadata (incl. the ADR
process and `docs/adr/` home), and the rules for AI-assisted changes. PR review mechanics live in
[code-review.md](code-review.md); *when* a decision warrants an ADR is set by
[architecture.md](../design/architecture.md) §4.

---

## 1. Commit conventions

- **Conventional Commits**: `type(scope): summary`. Common types: `feat`, `fix`, `refactor`,
  `test`, `docs`, `chore`, `perf`, `build`, `ci`. Scope is the area touched.
- **Atomic commits** — one logical change each. Don't mix a refactor with a behaviour change.
- Imperative mood ("add", "fix", not "added"/"fixes"). Explain the *why* in the body.
- Don't commit commented-out code, debug prints, or secrets.
- **Enforce the format** with commitlint (`commit-msg` hook) + a CI check, so release automation
  (release-please/changesets) gets clean input. See [ci-cd.md](../platform/ci-cd.md) §7.

## 2. Branches & PRs

- Work on a branch; open a PR into the main branch. Don't push directly to it.
- A PR is mergeable only when **all CI gates are green** (lint, format check, type-check, tests,
  build for each stack). Enforce with a branch ruleset + CODEOWNERS — see [ci-cd.md](../platform/ci-cd.md) §6.
- Rebase/squash noisy WIP history before merge so the main branch stays readable.
- Force-pushing a shared branch: use `--force-with-lease`, never bare `--force`.

## 3. What never gets committed

The `.gitignore` enforces this; the policy behind it:

- **Secrets & env:** ignore every `.env*` variant; commit only `*.example` templates. Real
  credentials never enter git history. (Back this with secret scanning — [security.md](security.md).)
- **Generated artifacts:** build output (`dist/`, `build/`), caches (`.ruff_cache/`,
  `.pytest_cache/`, `.vite/`, `node_modules/`, `.venv/`), and any uploads/outputs/databases that
  regenerate from source or scripts.
- **AI assistant folders & their planning docs** — see §4.

## 4. AI-assistant hygiene

Building with AI coding assistants is encouraged. The line to hold is **scratch vs. shared rules**:
per-developer working state never gets committed, but the reviewed instruction files that *are*
the team's source of truth do.

- **Never commit per-developer scratch:** assistant working dirs and local settings —
  `.claude/settings.local.json`, chat/session history, caches, and the working folders of
  `.aider*`, `.continue/`, `.roo/`, `.cline/`, and anything matching `*superpowers*` / similar.
  Default-ignore the assistant dirs (`.claude/`, `.cursor/`, `.codex/`, `.gemini/`, `.windsurf/`)
  and **carve out only the specific reviewed rule files** you intend to share (see the `.gitignore`
  in this kit for the pattern).
- **Generated TDD/SDD planning docs stay out of the repo.** Spec/plan documents produced by
  agent workflows are scratch artifacts — useful locally, but gitignored. Distil anything durable
  into real docs and commit *that* instead.

**What *is* committed for AI agents** — the shared, reviewable source of truth every assistant and
human reads:

- A tool-agnostic [`AGENTS.md`](../../AGENTS.md) plus the canonical `standards/` docs.
- Thin, single-source **per-tool pointer files** that defer to `AGENTS.md` (no duplicated rules):
  `CLAUDE.md`, `GEMINI.md`, `.github/copilot-instructions.md`, `.cursor/rules/*.mdc`,
  `opencode.json`. These let Gemini / Cursor / Copilot / opencode pick up the same rules.
- **Agent Skills** (`skills/`) and any opt-in **agent hooks** a repo installs as its shared product
  (`.claude/hooks/` + `.claude/settings.json`, generated from the kit's `hooks/` via
  `init.sh --with-hooks`). Per-developer *installs* of a skill into `~/.claude/skills/` remain local.

### Context: one session, one task

A coding agent works from its context window, and old or irrelevant text in it makes results worse.
(Building an agent rather than using one → [ai-engineering.md](ai-engineering.md) §5.)

- **Start a fresh session for unrelated work.** Compact only when the next step needs the history, at a
  natural stop such as after a commit, and say what to keep: the goal, constraints, decisions, failed
  approaches, test commands.
- **After two failed corrections, start over** with one better prompt that includes what you learned. The
  failed attempts stay in context and pull the next answer towards them.
- **Send broad searches and long reading to a subagent**, and ask for conclusions with file paths and
  line numbers. For a lookup of a few steps, a subagent costs more than it saves.
- **Keep noise out:** disconnect MCP servers you aren't using, and filter logs before pasting them.
- **Leave a trail outside the session.** Small commits and a gitignored progress note let the next session
  resume without the old conversation.

### Memory: put each fact where it belongs

| What | Where | Shared? |
|---|---|---|
| Rules every agent and human must follow | `AGENTS.md`, reviewed like code | committed |
| Rules for one folder or service | nested `AGENTS.md`, or a path-scoped rule file | committed |
| Something that must happen every time | a hook, a permission rule or CI | committed |
| A long procedure needed now and then | a skill | committed |
| Why a decision was made | an ADR (§6) or the commit message | committed |
| One person's preferences | the assistant's own memory, or a local rules file | never committed |
| State of the task in progress | a gitignored note | never committed |

- **Text is advice; a hook is enforcement.** If agents keep missing a written rule, move it to a hook or
  CI instead of writing it louder.
- **Keep `AGENTS.md` short: under 200 lines.** It loads in every session, and longer files are followed
  less well. Codex also stops loading instruction files at 32 KiB combined by default. Write down what the
  code can't show (commands, traps, unwritten decisions), not what an agent can read for itself.
- **Don't let the team depend on one person's agent memory.** It lives on one machine and nobody reviews
  it. When a saved fact turns out to matter to everyone, move it to `AGENTS.md` or the docs.
- **Review saved memory now and then.** Delete what is stale, and check that a file or function it names
  still exists before acting on it. Never save secrets or customer data there.

## 5. Local enforcement: pre-commit + a task runner

- **pre-commit** is the universal local-hook framework — one version-pinned `.pre-commit-config.yaml`
  runs the same formatters/linters/secret-scanners locally and in CI, so they never drift. It's
  also the carrier for gitleaks, ruff, biome, zizmor, etc. Run `pre-commit run --all-files` as a
  CI job too. (Template: `templates/pre-commit-config.yaml`.)
- **A task runner gives one discoverable entrypoint** for every repeatable command. Prefer
  **`just`** (Make's ergonomics without the footguns). Every repo exposes the same target
  contract: `setup`, `lint`, `fmt`, `test`, `build`, `ci`. Onboarding becomes "install just, run
  `just setup`." (Template: `templates/justfile`.)

## 6. Repo meta files seniors expect

Encode review ownership, contribution rules, and consistency as repo state, not tribal knowledge:

- **`.editorconfig` + `.gitattributes`** — kill cross-OS indent/CRLF churn before it reaches a
  linter or a diff. (Templates at the kit root.)
- **`CODEOWNERS`** keyed to teams with a catch-all fallback; tie it to "require code-owner review."
- **`SECURITY.md`** (private disclosure contact), **`CONTRIBUTING.md`**, **PR/issue templates**,
  **`LICENSE`**.
- **ADRs** (Architecture Decision Records, MADR/Nygard) in `docs/adr/` for *significant* decisions
  with multiple viable options — context → decision → consequences. Immutable: supersede, never
  edit an accepted record. This is the decision-level home for "document everything reusable."

## 7. Documentation policy

- **Document everything reusable**: architecture, data/format specs, algorithms, and standards
  live in `docs/`. Keep them **verified against the code** — a doc that contradicts the codebase
  is a bug. Where practical, make the README quickstart a CI-executed contract and link-check docs.
- **Do not** commit throwaway AI planning/spec scratch (see §4).
- Keep `README.md` and `docs/` current when behaviour or interfaces change — in the same PR.
- Generate `CHANGELOG.md` (Keep a Changelog) from Conventional Commits via release automation
  rather than maintaining it by hand. See [ci-cd.md](../platform/ci-cd.md) §7.

## Definition of done

- [ ] Conventional Commits, atomic; branch + PR, never push to `main`; `--force-with-lease` only
- [ ] pre-commit installed and green; the task runner exposes `setup/lint/fmt/test/build/ci`
- [ ] Repo meta in place: `.editorconfig`, `.gitattributes`, CODEOWNERS, SECURITY.md, PR/issue templates
- [ ] `.gitignore` covers secrets, build artifacts, and AI-assistant folders; no AI planning docs committed
- [ ] `AGENTS.md` under 200 lines; rules that must always hold are in a hook or CI; nothing the team needs lives only in one person's agent memory
- [ ] Docs (README/`docs/`) updated in the same PR as the behaviour they describe

**Sources:** [Claude Code best practices](https://code.claude.com/docs/en/best-practices) · [Claude Code memory](https://code.claude.com/docs/en/memory) · [Codex: AGENTS.md](https://developers.openai.com/codex/guides/agents-md)
