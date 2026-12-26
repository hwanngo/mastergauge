# Scripts

Kit tooling. What an adopter runs is `bash` + `awk`/`grep`/`diff`, so their CI needs no install. The kit's
own gates are Go, in [`cmd/mastergauge`](../cmd/mastergauge/main.go), as
[ADR 0001](../docs/adr/0001-go-for-blocking-agent-hooks.md) sets out. All scripts follow the shell standard
([`standards/languages/shell.md`](../standards/languages/shell.md)) and the shared header format
(`templates/script-header.sh`).

| Script | Purpose | Used by |
|---|---|---|
| [`bootstrap.sh`](bootstrap.sh) | One-command adoption: vendor the kit as a pinned submodule (`.mastergauge`) then run `init.sh`. Run from a kit clone inside your target repo. `--ref`/`--url`/`--allow-unpinned`; other flags pass through. No `curl\|sh`. | adopters |
| [`init.sh`](init.sh) | Apply the kit to a repo: detect stack, **generate** per-tool pointer files, drop in matching templates, write a CI workflow with the jobs the project needs, write `.mastergauge.toml`. `--target`/`--dry-run`/`--force`/`--with-hooks`. `mastergauge init` is the same in Go, and `tests/gates/init-go.test.sh` compares the two. | adopters |
| [`check-sync.sh`](check-sync.sh) | Drift check: compare a repo's pinned version + managed files against the kit, including declared divergences (`--print-diverge DEST` emits a ready-to-paste entry). The kit self-adopts, so it runs this on itself too. | adopters' CI + this repo's CI + `just gates` |
| [`bump-version.sh`](bump-version.sh) | Set the kit version everywhere at once (VERSION, all skill `metadata.version`, template, plugin, package.json) so the version-consistency gate stays green. `usage: bump-version.sh X.Y.Z` | releases |
| [`cli.sh`](cli.sh) | The `mastergauge` command of the npm package: it runs the prebuilt Go command, and `bootstrap.sh` for `adopt` on a platform without one. | adopters |
| [`build-binaries.sh`](build-binaries.sh) | Build the Go commands into `prebuilt/` for macOS and Linux, arm64 and amd64. The same commit gives the same bytes anywhere. | `npm pack` and `npm publish` |
| [`build-gemini-extension.sh`](build-gemini-extension.sh) | Pack the skills and standards as a Gemini CLI extension, which the release attaches. | the release workflow |
| [`build-plugin-branch.sh`](build-plugin-branch.sh) | Commit the npm package's files, less the binaries, on top of the `plugin` branch and print the commit. Pushes nothing. | the release workflow |

## The kit's own gates

`go run ./cmd/mastergauge <command>`, from the folder to check. `just gates` and CI run them all except
`score-eval`, which `just test` runs. They print every problem they find, and none passes when it found
nothing to examine: the count in the output is the check on the check.

| Command | Purpose |
|---|---|
| `check-skills [name]` | Audit every `SKILL.md` against the Agent Skills spec + the mastergauge template: frontmatter, `name`==dir, a description that is loadable YAML (an unquoted value containing a colon-then-space is rejected) and trigger-phrased once unquoted, `license`+`metadata.version`(==VERSION), the `Full standard:`/`## Done` spine, language-tagged fences, every `*.md` pointer resolving from the skill dir or the repo root, no leaked `<tag>` scaffolding, no drift markers. |
| `check-standards [doc]` | Audit every markdown doc under `standards/`, at any depth, against the doc template: H1, bare `## Definition of done` (index READMEs and `self-audit.md` are exempt from that one rule, and say so), periodised `## N.` headings, language-tagged fences, no leaked `<tag>` scaffolding; reports docs with no dedicated skill. |
| `check-agents` | Audit every `agents/*.md` subagent definition against the Claude Code subagent format: well-formed frontmatter, `name`==filename, a loadable, trigger-phrased `description`, well-formed optional `tools:`/`model:`, a body that routes to a real `standards/*.md`, every `*.md` pointer resolving to a file inside the repo, no drift markers. `agents/README.md` is skipped by name as the directory index. |
| `check-skill-quality` | **Warn-only** description-quality gate: vague verbs, boilerplate openings, openings duplicated across skills. Warnings never fail the build; zero skills examined does. |
| `check-links [dir]` | Check that every internal Markdown link, `#fragment` and `file.md §N` mention resolves. |
| `check-evals` | Check the eval cases: see [`evals/README.md`](../evals/README.md). |
| `score-eval KEY FINDINGS [--meta FILE]` | Score an agent's findings against a case's answer key. |
| `skill-catalog` | Print [`skills/CATALOG.md`](../skills/CATALOG.md), an index of every skill by domain. `just skill-catalog` writes it, and CI fails when the committed copy is stale. |

`mastergauge adopt`, `init` and `check-sync` do what `bootstrap.sh`, `init.sh` and `check-sync.sh` do. The
scripts stay because an adopter may have no Go; tests compare each pair.

**Convention:** a script that aborts on the first error uses `set -euo pipefail`; one that has to report
every problem leaves out `-e`. Each script's header says which and why.
