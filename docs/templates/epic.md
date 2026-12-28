# Template for an epic

An epic bundles larger outcomes within a milestone. The binding rules are in
[Task Management, section 4](../task-management.md#4-task-types-and-hierarchy),
[section 5](../task-management.md#5-mandatory-and-recommended-fields) and
[section 6](../task-management.md#6-milestones).

## Field and title

- **Title:** `[epic] {{epic-title}}`
- **CLI type:** `task`
- **Mandatory details:** description (`-d`), `--milestone`, `--assignee`,
  `--ref` for the specification and sources, and at least one individually
  checkable `--ac`.
- **Parent:** none; the epic hangs directly on the milestone.

## Description text

### Goal, scope and measurable outcome

{{epic-goal-context-scope-and-outcome}}

### Acceptance criteria

- {{individually-checkable-epic-criterion-1}}
- {{individually-checkable-epic-criterion-2}}

### Definition of Ready

- Goal, scope and measurable outcome are described.
- The stories can be derived from the epic outcome.

### Definition of Done

- All assigned stories are `Done` or `Cancelled`.
- The epic outcome is proven against the acceptance criteria.

`--ac` values contain no commas. The full definition and hierarchy are in
[Task Management](../task-management.md#4-task-types-and-hierarchy).

## CLI command

```bash
scripts/backlog.sh task create "[epic] {{epic-title}}" \
  --type task \
  --description "{{epic-goal-and-context}}" \
  --milestone {{milestone-id}} \
  --assignee {{role}} \
  --ref docs/SPECS.md#4-functional-requirements \
  --ac "{{epic-acceptance-criterion-1}}" \
  --ac "{{epic-acceptance-criterion-2}}"
```
