# Template for a story

A story describes a user- or domain-visible outcome within an epic. The binding
rules are in
[Task Management, section 4](../task-management.md#4-task-types-and-hierarchy)
and [section 5](../task-management.md#5-mandatory-and-recommended-fields).

## Field and title

- **Title:** `[story] {{story-title}}`
- **CLI type:** `task`
- **Parent epic:** `{{epic-task-id}}`, set with `--parent`.
- **Milestone:** `{{milestone-id}}`; every work item belongs to exactly one
  milestone and gets `--milestone`.
- **Mandatory details:** description (`-d`), `--parent`, `--milestone`,
  `--assignee`, `--ref` for the specification and sources, and at least one
  individually checkable `--ac`.

## Description text

### Benefit and outcome

{{user-or-domain-need-and-outcome}}

### Acceptance criteria

- {{individually-checkable-story-criterion-1}}
- {{individually-checkable-story-criterion-2}}

### Definition of Ready

- User or domain benefit and checkable acceptance criteria are described.
- Dependencies and the associated epic are named.

### Definition of Done

- All assigned tasks are `Done` or `Cancelled`.
- The story criteria are proven.

Do not use commas in `--ac` values. Details on hierarchy and status are in
[Task Management](../task-management.md#4-task-types-and-hierarchy).

## CLI command

```bash
scripts/backlog.sh task create "[story] {{story-title}}" \
  --type task \
  --description "{{story-benefit-and-context}}" \
  --parent {{epic-task-id}} \
  --milestone {{milestone-id}} \
  --assignee {{role}} \
  --ref docs/SPECS.md#4-functional-requirements \
  --ac "{{story-acceptance-criterion-1}}" \
  --ac "{{story-acceptance-criterion-2}}"
```
