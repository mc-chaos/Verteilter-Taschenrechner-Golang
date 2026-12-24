# Architecture Decision Records (ADR)

[README](../../README.md) → [docs/index.md](../index.md) →
[architecture.md](../architecture.md) → **adr/README.md**

This directory contains the project's Architecture Decision Records (ADRs).

## Purpose

ADRs document important architecture and technology decisions so they can be
traced: context, decision, consequences and alternatives.

## Task requirement

An ADR is never created without a task. Once `backlog/` is initialized, every
ADR needs its **own task of type `decision`** that links the record via
`--doc`; the record names the task ID back. As long as there is no initialized
backlog (pre-project), the task ID is dropped and the pull request is the
evidence. From project start, the task requirement applies without exception.
See [Task Management](../task-management.md) and
[Principles](../principles.md).

## Naming convention

```text
ADR-NNN-{{short-title}}.md
```

- `NNN` is three digits and sequential (ADR-001, ADR-002, ...).
- `{{short-title}}` in kebab-case.
- Only letters, digits and `-`.

## Status values

| Status | Meaning |
|--------|---------|
| `proposed` | proposal, not yet decided |
| `accepted` | accepted and valid |
| `rejected` | rejected |
| `deprecated` | outdated but still referenced |
| `superseded` | replaced by a newer ADR (give a reference) |

## Template

Create a new ADR file based on this template:

````markdown
# ADR-NNN: {{title}}

## Date and author

- **Date:** {{YYYY-MM-DD}}
- **Author:** {{name or role}}

## Task ID

`{{task-id}}`

## Status

`proposed`

## Context

{{why-is-a-decision-needed}}

## Decision

{{decision}}

## Consequences

- Positive: {{positive-consequences}}
- Negative: {{negative-consequences}}
- Risks: {{risks}}

## Alternatives

- {{alternative}} — rejected because {{reason}}

## References

- {{references}}
````

## Index

| ADR | Title | Status |
|-----|-------|--------|
| [ADR-001](ADR-001-integer-arithmetic.md) | Integer Arithmetic with math/big | accepted |
| [ADR-002](ADR-002-async-jobs-redis-streams.md) | Asynchronous Jobs with Redis Streams | accepted |
| [ADR-003](ADR-003-soap-frontend-backend.md) | SOAP 1.1 Between Frontend and Backend | superseded by ADR-014 |
| [ADR-004](ADR-004-postgres-history.md) | PostgreSQL as the Single History Store | accepted |
| [ADR-005](ADR-005-static-webui-nginx.md) | Static WebUI Behind nginx | accepted |
| [ADR-006](ADR-006-rootless-podman-compose.md) | Rootless Podman and Compose on a Single Host | accepted |
| [ADR-007](ADR-007-anonymous-first-rauthy-m10.md) | Anonymous First, Rauthy Authentication in M10 | superseded by ADR-013 |
| [ADR-008](ADR-008-opentelemetry-otel-tui.md) | OpenTelemetry from the Start, Displayed with otel-tui | accepted |
| [ADR-009](ADR-009-idiomatic-go-layout.md) | Idiomatic Go Layout Instead of the Template's src/ | accepted |
| [ADR-010](ADR-010-robot-playwright-acceptance.md) | Robot Framework and Playwright for Acceptance Tests Only | accepted |
| [ADR-011](ADR-011-operator-service-split.md) | Separate service binaries in M5 | accepted |
| [ADR-012](ADR-012-async-calculation-split.md) | Asynchronous Calculation Split Between Backend and Result Worker | accepted |
| [ADR-013](ADR-013-login-required.md) | Login Required, No Anonymous Use | accepted |
| [ADR-014](ADR-014-grpc-between-frontend-and-backend.md) | gRPC Between Frontend and Backend | accepted |

## Process

1. Create a feature branch (see [AGENTS.md](../../AGENTS.md)).
2. Create a new ADR file from the template.
3. Name the task ID of the triggering task in the record file. The task has
   type `decision` and links the file via `--doc`.
4. Enter it in the index here and, if applicable, link it in
   [architecture.md](../architecture.md).
5. Open a pull request and merge.
