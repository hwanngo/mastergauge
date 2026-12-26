# AGENTS.md — instructions for AI coding agents

Tool-agnostic guidance for any AI assistant working in a repo that follows **mastergauge**.
Humans: see [`.mastergauge/standards/`](.mastergauge/standards/README.md).

> **The canonical standards live in [`.mastergauge/standards/`](.mastergauge/standards/README.md).**
> This file is a summary, not a replacement.

## Project

- **Name:** widget-api
- **What it is:** internal widget catalogue API
- **Stack:** Python (FastAPI), no deploy target yet

## Hard rules (do not violate)

1. **Python → `uv`. Never `pip`.** Commit `uv.lock`.
2. **Format + lint with ruff**; let CI enforce it.
3. **Type-check with Pyright** and keep it green.
4. **CI is hardened:** pin Actions to SHA, least-privilege `permissions:`, OIDC over static keys.
5. **Never commit** secrets, per-developer AI-assistant scratch/settings, or AI planning docs.
