# Review: {{title}}

## Assignment and scope

Review {{task-id}} and the associated diff: {{files-branch-or-pr}}.
Besides the diff, read the touched code, callers, tests and relevant
documentation. Follow the actual data flow and take into account the
expected load documented in the project.

## Review categories

- **Bug:** wrong result, crash, edge case or corrupted caller.
- **Risk:** security vulnerability, data loss or fragile error handling.
- **Scale:** failure under the expected load, such as races or unchecked
  growth.
- **Missing Test:** risky new logic without a test that exposes a defect.
- **Speed:** relevant slowdown or demonstrable cost in a hot path.
- **Lean:** unnecessary code, existing reuse or unfounded abstraction.

## Review rules

- Every finding needs a concrete case: this input or situation leads to
  this wrong result. No finding without a demonstrable case.
- Before the report, re-read the affected lines and check callers,
  boundary conditions and evidence against the actual code.
- A `shortcut:` comment with a named limit and escalation date is a
  documented decision, not a finding. Only if the expected use already
  exceeds the limit is it relevant.
- Propose the smallest working fix. No vague requests like "consider
  refactoring".
- Write compactly: one finding per line or clearly separated block. No
  introductions like "I noticed that …", no hedging and no repetition of
  what the diff already shows.
- Use exact line numbers and write symbol names in backticks. When unsure,
  ask a real question instead of a finding disguised as a suggestion.
- Every finding has four parts: **What is it?**, **Problem**, **Fix** and
  **What happens if we leave it?**

## Result and storage

Store the verdict under `review/{{gate}}/{{task-id}}.md`. Use only the
project schema:

- `pass` — no blocking findings.
- `fail` — at least one concretely evidenced, still open defect; with file,
  line and proof.
- `fail-mit-Auflagen` — approval with individually checkable conditions.

List the review categories and findings compactly. Do not adopt a deviating
verdict schema. If something relevant could not be checked, state it
explicitly.
