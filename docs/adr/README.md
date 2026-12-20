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
| — | No entries yet | — |

## Process

1. Create a feature branch (see [AGENTS.md](../../AGENTS.md)).
2. Create a new ADR file from the template.
3. Name the task ID of the triggering task in the record file. The task has
   type `decision` and links the file via `--doc`.
4. Enter it in the index here and, if applicable, link it in
   [architecture.md](../architecture.md).
5. Open a pull request and merge.
