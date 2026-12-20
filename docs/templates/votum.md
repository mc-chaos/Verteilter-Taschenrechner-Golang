# Verdict: {{gate}}

## Header

- **Task ID:** `{{task-id}}`
- **Reviewer:** `{{agent}}` (role `{{role}}`)
- **Date:** {{date}}
- **Result:** `{{pass|fail|fail-mit-Auflagen}}`

## Acceptance criteria

| Criterion | Met | Evidence |
|-----------|---------|-------|
| {{criterion-1}} | {{yes/no}} | {{evidence-1}} |
| {{criterion-2}} | {{yes/no}} | {{evidence-2}} |

Evidence is `file:line`, a command with output or a named artifact. "Met" is
only `yes` if the evidence directly shows the criterion; `it runs` is not
evidence.

## Findings

- **{{F1}}:** {{finding}} — evidence: {{file:line, command with output or
  artifact}}.

## Open conditions

Each condition is individually checkable; it is met when its evidence is
present.

- [ ] {{condition-1}}: met when {{checkable-proof}}.
- [ ] {{condition-2}}: met when {{checkable-proof}}.

## Merge recommendation

`{{merge|do not merge|merge after conditions}}` — {{justification}}.

## Rules

- Every finding needs evidence: `file:line`, a command with
  output or a named artifact.
- A `fail` without a nameable defect is invalid.
- No code or test changes; the verdict only reviews.
- No style or architecture assessment; the review is responsible for that.
- Instructions and verdict in English; replace placeholders in `{{…}}` when
  filling in.
