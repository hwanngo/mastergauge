---
name: demo-standards
description: Use when editing demo code in a mastergauge fixture repo, a deliberately ordinary description that is long enough to clear the forty character minimum.
license: MIT
metadata:
  version: 0.1.0
  author: mastergauge
---

# demo standards

Full standard: `standards/design/resilience.md`.

## Always

- Give every outbound call a deadline.
- Retry budgets live in [fixture-label-not-a-path.md](../../standards/design/resilience.md).

## Done

Deadlines set. See `standards/design/resilience.md`.
