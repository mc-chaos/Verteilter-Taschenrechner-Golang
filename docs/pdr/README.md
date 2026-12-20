# Product Decision Records (PDR)

[README](../../README.md) → [docs/index.md](../index.md) → **pdr/README.md**

This directory contains the project's Product Decision Records (PDRs).

## Purpose and scope

PDRs capture product and scope decisions in a traceable way. ADRs document
architecture decisions. Where they overlap, every decision that changes the
architecture is recorded as an ADR.

## Task requirement

A PDR is never created without a task. Once `backlog/` is initialized, every
PDR needs its **own task of type `decision`** that links the record via
`--doc`; the record names the task ID back. As long as there is no
initialized backlog (pre-project), the task ID is dropped and the pull
request is the evidence. From project start, the task requirement applies
without exception. See [Task Management](../task-management.md) and
[Principles](../principles.md).

## Naming convention

```text
PDR-NNN-{{short-title}}.md
```

- `NNN` is three digits and sequential (PDR-001, PDR-002, ...).
- `{{short-title}}` is in kebab-case.
- Only letters, digits and hyphen are allowed.

## Status values

| Status | Meaning |
|--------|---------|
| `proposed` | proposal, not yet decided |
| `accepted` | accepted and valid |
| `rejected` | rejected |
| `deprecated` | outdated but still referenced |
| `superseded` | replaced by a newer record |

For status `superseded`, link the replacing record.

## Binding inline template

Create new PDR files based on this template:

````markdown
# PDR-NNN: {{title}}

## Date/Author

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

Maintain the index manually:

| PDR | Title | Status |
|-----|-------|--------|
| [PDR-001-integer-calculator.md](PDR-001-integer-calculator.md) | Integer calculator with asynchronous processing, anonymous first and a bilingual UI | `accepted` |

## Process

1. Create a branch (see [AGENTS.md](../../AGENTS.md)).
2. Create the PDR file from the binding template and name the task ID in it.
3. Maintain the index here.
4. Link the file in [docs/SPECS.md](../SPECS.md) and in the triggering task.
   The task has type `decision` and links the record via `--doc`.
5. Open a pull request.
