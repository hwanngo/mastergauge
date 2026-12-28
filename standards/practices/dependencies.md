# Package Managers & Dependency Policy

How dependencies are chosen, pinned, and kept current across ecosystems. This doc owns
package-manager choice and version policy; supply-chain *scanning*, SBOM, and signing live in
[security.md](security.md) — this doc links there rather than restating it.

---

## 1. One manager per project

**New project:**

| Ecosystem | Manager | Lockfile (committed) | CI install |
|---|---|---|---|
| Python | **uv** | `uv.lock` | `uv sync --locked` |
| Node | **pnpm** | `pnpm-lock.yaml` | `pnpm install --frozen-lockfile` |
| Go | **go modules** | `go.sum` | `go mod download` (build `-mod=readonly`) |

**Existing project: keep the manager its lockfile names.** Never run another one in it: that writes a
second lockfile, and the two drift apart. `templates/justfile` picks the manager by the lockfile, and `init`
writes a CI workflow that uses it. Dependabot and pre-commit you edit yourself:

| Lockfile | Manager | CI install | Runs a tool | Dependabot |
|---|---|---|---|---|
| `package-lock.json` | npm | `npm ci` | `npm exec --no -- <tool>` | `npm` |
| `yarn.lock` | Yarn | `yarn install --immutable` (Yarn 1: `--frozen-lockfile`) | `yarn run <tool>` | `npm` |
| `bun.lock` | Bun | `bun install --frozen-lockfile` | `bun run <tool>` | `bun` |
| `poetry.lock` | Poetry | `poetry check --lock && poetry install` | `poetry run <tool>` | `pip` |
| `pdm.lock` | PDM | `pdm install --frozen-lockfile` | `pdm run <tool>` | none: use Renovate |
| `Pipfile.lock` | Pipenv | `pipenv sync --dev` | `pipenv run <tool>` | `pip` |
| `requirements.txt` | pip | `pip install -r requirements.txt` | `python -m <tool>` | `pip` |

Drop the `uv-lock` hook from `.pre-commit-config.yaml` in a project that is not on uv: it writes a `uv.lock`.

**Tell the team what they could have**, once, and leave the choice to them. The move is a PR of its own:

- **uv** is one tool for the Python version, the environment, the lockfile and the tools, and installs much
  faster. From pip: [the uv guide](https://docs.astral.sh/uv/guides/migration/pip-to-project/). From
  Poetry, Pipenv or pip-tools: `uvx migrate-to-uv`, a third-party tool, so review what it writes.
- **pnpm** keeps one copy of each package per machine, does not let code import a package it never declared,
  and blocks install scripts by default. `pnpm import` turns an npm or Yarn lockfile into `pnpm-lock.yaml`.

### Other ecosystems

Most have one manager that everyone uses, so there is nothing to choose:

| Ecosystem | Manager | Worth knowing |
|---|---|---|
| Rust · Elixir · Dart/Flutter · Zig | Cargo · Mix/Hex · pub · `build.zig.zon` | Part of the toolchain |
| PHP | Composer | The faster rewrites are not a full replacement yet |
| .NET | NuGet, by the `dotnet` CLI | Paket: keep it where a project has it |
| Ruby | Bundler | **rv** is the uv of Ruby, before 1.0; see [ruby.md](../languages/ruby.md) |
| JVM | Gradle (Kotlin DSL) | Maven is as well supported: keep it. JetBrains archived Amper in 2026 |
| Swift | SwiftPM | The CocoaPods registry is read-only; see [swift.md](../languages/swift.md) |
| Solidity | Foundry with Soldeer | Keep Hardhat with npm where a project has it |

### Version managers

rbenv, SDKMAN, nvm, fnm, pyenv, mise and asdf install the **language**, not the packages. Which one is on a
laptop is each developer's choice. What the team shares is the **committed pin file**, and CI reads the same
one:

| Language | Pin file | Read by |
|---|---|---|
| Python | `.python-version` | uv, pyenv, mise\* |
| Node | `.nvmrc` | nvm, fnm, mise\* |
| Ruby | `.ruby-version` | rbenv, rv, mise\* |
| Java | `.sdkmanrc` | SDKMAN, mise\* |
| Go · Rust | `go.mod` · `rust-toolchain.toml` | the toolchain itself |
| Swift · Flutter | `.swift-version` · `.fvmrc` | swiftly · FVM |
| Several at once, and Elixir | `.tool-versions` | asdf, mise |

\* mise reads a language's own file only once you allow it:
`mise settings add idiomatic_version_file_enable_tools <language>`.

New project with no preference: uv for Python, **mise** for the rest. Existing project: keep the pin file it
has, and do not add a second one that can disagree with it.

### Working with the lockfile

- Add/remove deps through the manager so the manifest **and** lockfile update together, and
  commit both in the same change:

  ```bash
  uv add <pkg>          uv add --dev <pkg>          uv remove <pkg>
  pnpm add <pkg>        pnpm add -D <pkg>           pnpm remove <pkg>
  ```

- Lockfiles are the contract. CI installs frozen; if the lockfile is out of date the build
  fails — regenerate it locally and commit, don't loosen CI.

## 2. New project: latest stable. Existing project: its own versions

This covers the language, the runtime, frameworks, libraries and tools alike. A project is **existing**
once it has a lockfile or code that a team runs.

**New project:** start on the **latest stable** release of each (the active LTS for a runtime that has
one). Check the current release first; don't take it from memory. No pre-releases without a reason
written down in the PR.

**Existing project:** **keep what it uses.** The team's code runs on those versions, and other people's
work breaks when they move.

- Read the versions from the manifest, the lockfile and the runtime pin (`.nvmrc`, `.python-version`,
  `go.mod`) before writing code, and use only what those versions have.
- Never upgrade, downgrade or swap a language, framework or dependency as a side effect of a feature, a
  fix or adopting this kit. The lockfile diff shows only what the task needed.
- A **new** package goes in at the newest version that works with the ones already there. If it needs one
  of them upgraded, stop and ask.
- Upgrade in a PR of its own that the team agreed to, one major at a time, with the gates passing (lint,
  type-check, tests, build) and the container images building.
- Suggest an upgrade when it matters: a version past its end of life, or one that blocks the task.
  Regular small upgrades cost less than one big migration, so propose them; don't slip them in.

**Both:** treat published advisories (CVEs / GHSAs) as **priority work**, not backlog. In an existing
project, take the smallest upgrade that has the fix, and say so if that is a new major.

### Checking for outdated / vulnerable packages

```bash
# Python
uv lock --upgrade            # upgrade PR only: bump the lockfile to latest allowed
uv pip list --outdated       # see what's behind

# Node
pnpm outdated                # see what's behind
pnpm update --latest         # upgrade PR only: bump (review the diff!)
pnpm audit                   # known advisories in the dependency tree

# Go
go list -u -m all            # see what's behind
govulncheck ./...            # reachable vulnerabilities
```

## 3. Pinning vs. ranges

- **Application dependencies:** caret/compatible ranges in the manifest are fine **because
  the lockfile pins exact versions** — the lockfile is what gets installed.
- **Tools whose output gates CI** (formatters/linters — e.g. Biome) are **pinned to an exact
  version** so a background upgrade can't suddenly reformat the world and break CI. Bump them
  deliberately in their own PR.
- **Docker base images & GitHub Actions:** pin by **digest / commit SHA** as the default (tags
  are mutable). See [docker.md](../platform/docker.md) and [ci-cd.md](../platform/ci-cd.md).
- **Lockfile is law in CI:** fail on drift (`uv lock --check`, `pnpm install --frozen-lockfile`,
  `go mod tidy` diff-check). Keep dependency **lifecycle scripts** allowlisted (pnpm blocks them
  by default) so a compromised `postinstall` can't run.

## 4. Recommended automation

- A scheduled dependency updater — **Dependabot** is the default (template:
  `templates/dependabot.yml`); reach for **Renovate** (`templates/renovate.json`) when you need
  its richer grouping/scheduling — opening grouped upgrade PRs across the package managers,
  GitHub Actions, and Docker base images, configured with a **cooldown** (`minimumReleaseAge`)
  so freshly-published (possibly malicious) versions don't auto-merge; CVE patches bypass it.
- **Vulnerability scanning** per ecosystem and on built images — see [security.md](security.md)
  §2 for the full matrix (pip-audit / pnpm audit / govulncheck / Trivy) and SBOM/provenance.

These make "stay current" automatic rather than manual — adopt them per repo as capacity allows.

## 5. Shared quality-gate defaults

So gates stay auditable (a number, not a vibe), the kit's canonical defaults — referenced by
the per-stack docs and `self-audit.md`:

- **Test coverage floor:** **80% line / 60% branch**, enforced in CI and ratcheted upward; never
  target 100% (it rewards testing trivia). New code should not lower the floor.
- **Lint/format:** zero errors; CI runs the format-check, not just the linter.
- **Type-check:** zero new errors on the touched surface.

Projects may raise these; they may only lower them with a documented, reviewed waiver.

## Definition of done

- [ ] One manager per project, the one it already had if it is not new; one version pin per language
- [ ] Manifest **and** lockfile committed together; CI installs frozen and fails on drift
- [ ] New project: everything at latest stable. Existing project: versions unchanged, except in an upgrade PR the team agreed to
- [ ] Published advisories triaged as priority work
- [ ] CI-gating tools pinned to an exact version; base images / Actions pinned by digest/SHA; lifecycle scripts allowlisted
- [ ] Scheduled updater (Dependabot by default) with a release **cooldown** configured
