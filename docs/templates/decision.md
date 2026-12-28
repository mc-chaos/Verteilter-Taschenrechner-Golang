# Template for a decision task

A decision task follows an architecture or product decision. The binding rules
are in
[Task Management, section 4](../task-management.md#4-task-types-and-hierarchy),
the [ADR process](../adr/README.md#task-requirement) and the
[PDR process](../pdr/README.md#task-requirement).

## Fields and title

- **Title:** `[decision] {{decision-title}}`
- **CLI type:** `task`
- **Document:** mandatory field `--doc`, pointing to exactly one record:
  `docs/adr/ADR-NNN-{{short-title}}.md` or
  `docs/pdr/PDR-NNN-{{short-title}}.md`.
- **Milestone:** `{{milestone-id}}`, set with `--milestone`.
- **Mandatory details:** description (`-d`), `--assignee`, `--ref` to the
  specification and sources, and individually checkable `--ac` criteria.

The ADR or PDR names the triggering task ID in its task field. `--doc` is
required; details on structure, status and index are in the
[ADR template](adr.md), the [PDR template](pdr.md) and the respective process
documents.

## Description text

### Decision question and context

{{question-constraints-and-affected-area}}

### Acceptance criteria

- {{decision-and-record-are-traceable}}
- {{record-names-the-task-id-and-is-linked-in-the-index}}

### Definition of Ready

- The decision question and its context are described.
- The associated ADR or PDR path is fixed.
- Specification and sources are linked with `--ref`.

### Definition of Done

- The linked record has status `accepted`, or the rejection is recorded in it
  with reasons.
- The record names the task ID back and is maintained in the responsible index.

## CLI command

```bash
scripts/backlog.sh task create "[decision] {{decision-title}}" \
  --type task \
  --description "{{decision-question-and-context}}" \
  --assignee {{role}} \
  --milestone {{milestone-id}} \
  --doc docs/adr/ADR-NNN-{{short-title}}.md \
  --ref docs/SPECS.md#4-functional-requirements \
  --ac "{{decision-and-record-are-traceable}}" \
  --ac "{{record-names-the-task-id-and-is-in-the-index}}"
```
