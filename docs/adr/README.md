# Architecture decision records

ADRs record decisions that are costly to reverse or that constrain multiple
parts of the system.

## Index

- [ADR-0001](0001-separate-cli-and-registry-repos.md) — separate CLI and
  registry repositories, one official registry.
- [ADR-0002](0002-nextjs-template-defaults.md) — Next.js template defaults and
  agent skills.
- [ADR-0003](0003-docker-and-ci-opt-in.md) — Docker and CI are opt-in overlays.
- [ADR-0004](0004-telemetry-leaves-by-stdout-and-otlp.md) — telemetry leaves
  generated apps by stdout logs and OTLP push only.
- [ADR-0005](0005-reversible-structured-patches.md) — record structured changes so
  `remove` can reverse them.

## Format

Use:

```markdown
# NNNN — Title

- Status: Proposed | Accepted | Superseded by NNNN
- Date: YYYY-MM-DD

## Context
## Decision
## Consequences
```
