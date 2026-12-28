# Template for a milestone

This template records goal, gate evidence and completion of a milestone. The
binding rules are in
[Task Management, section 6](../task-management.md#6-milestones) and in the
[planning gate](../task-management.md#planning-gate-before-a-milestone-starts).
The milestone table is maintained in [docs/PROJECT.md](../PROJECT.md).

## Fields and title

- **Identifier:** `{{M1-or-M1.1}}`
- **Title:** `{{milestone-title}}`
- **Status:** `planned` / `active` / `completed` / `abandoned`
- **Target date:** `{{YYYY-MM-DD}}` or `{{open}}`

The identifier follows `M<number>` or `M<number>.<number>`. The name used in
the CLI is recorded in the milestone table of [docs/PROJECT.md](../PROJECT.md)
with identifier, goal and status.

## Description text

### Goal

{{measurable-milestone-outcome}}

### Exit criteria

- [ ] {{checkable-exit-criterion-1}}
- [ ] {{checkable-exit-criterion-2}}

### Mandatory epics

- [ ] `[epic] {{implementation-epic}}`
- [ ] `[epic] {{test-epic}}`
- [ ] `[epic] {{documentation-epic}}`
- [ ] `[epic] {{review-and-hardening-epic}}`
- [ ] {{project-specific-component-epics-or-none}}

Every work item belongs to exactly one milestone. Epics get `--milestone`;
children are linked via `--parent`. See the
[milestone structure](meilensteine.md).

### Planning gate before status `active`

Check off every point with evidence; evidence and result go into the milestone
task or a linked planning record.

- [ ] Every story has at least one task. **Evidence:** {{evidence}}
- [ ] Every task meets the Definition of Ready and has an assignee.
  **Evidence:** {{evidence}}
- [ ] The dependency graph is acyclic. **Evidence:** {{evidence}}
- [ ] Exit criteria are formulated for every level. **Evidence:** {{evidence}}

Only after the complete check, record the marker `Planning-Gate: PASS` in the
comment or note of the milestone task. Without the marker the milestone does
not become `active`.

### Completion

- **Metrics:** {{result-and-measurements}}
- **Retro:** {{lessons-and-follow-up-actions}}
- **Gate evidence:** {{links-or-paths-to-evidence}}
- **Completion record:** {{task-comment-or-document}}

A milestone is complete when all assigned epics, stories and tasks are `Done`,
gate evidence is linked, metrics are captured and the retro is documented. The
full status and completion rules are in
[Task Management](../task-management.md#6-milestones).

## Command

```bash
scripts/backlog.sh milestone create "{{milestone-title}}"
scripts/backlog.sh milestone list --plain
```

The flags of `milestone create` are shown by `backlog milestone create --help`.
After creation, read the assigned ID with `scripts/backlog.sh milestone list
--plain` and update the milestone table in `docs/PROJECT.md`. Never pass a
guessed name: the CLI silently creates an unknown milestone.
