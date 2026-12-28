# Core principles

[README](../README.md) → [docs/index.md](index.md) → **principles.md**

Binding working principles for all agents and contributors.
Back-reference: [AGENTS.md](../AGENTS.md)

## 1. One channel to the human

Only the main agent talks to the human. Subagents do not ask the human
questions, not even indirectly via files.

**Consequence:** Subagents report `Blocked` with a precise error message. The
main agent condenses open points into a single decision question.

## 2. Knowledge lives in files

Every piece of information a later session needs is in a file in the
project directory. Chat history is volatile and does not count as a handover.

**Consequence:** Decisions in ADRs, tasks in `backlog/`, status in
`CHANGELOG.md`, rules in `AGENTS.md` and `docs/`. No handover only in chat.

## 3. Smallest verifiable unit

Every task is decomposed until a single agent can complete it in one session
— with an unambiguously verifiable result.

**Consequence:** One task, one goal, at least one acceptance criterion, one
piece of evidence.

## 4. Traceability before speed

Every decision has a record, every change a task, every task
a piece of evidence.

**Consequence:** Task ID in branch/PR, ADR for fundamental decisions,
commit history and checks as proof. Task and documentation reference each
other in both directions: the task names documentation via `--doc` and sources
via `--ref`; ADRs, PDRs and `docs/SPECS.md` name the triggering task ID. For
`CHANGELOG.md` as release documentation this back-link does not apply.

## 5. Separation of building and checking

Whoever builds something does not check it alone. Whoever checks did not
build it.

**Consequence:** Review by another person or a separate agent.
The author does not merge alone based on their own check. The orchestrator may
not approve their own changes; for these, judge and review must be delegated.

## 6. Spec before code

First specification, then contract, then test, then implementation. Every
coding session follows this sequence; code without a prior specification is a
process finding.

**Consequence:** Requirements in `docs/SPECS.md`, interfaces in
`docs/architecture.md`, test before implementation (TDD). Before the first
line of code the specification is present — for a behaviour change the spec
delta — and the task names it via `--ref`. If behaviour changes, the
specification is updated first, then the test, then the implementation.

## 7. One branch, one role

Write rights are spatially limited. A branch belongs to exactly one role.

**Consequence:** Write scopes in [docs/agents.md](agents.md); nobody
changes files outside their scope. Conflicts are handed over as a task,
not silently changed along the way.

## 8. No assumptions about the goal

If information is missing, it is asked for — not invented.

**Consequence:** On ambiguity, stop and ask. No silent assumptions in
code, documentation or task description.
At project start the
[clarification duty](project-start.md#clarification-before-the-start) applies:
every open question is asked before the first architecture decision.

## 9. Deliberate compromises and measurements

A deliberate compromise is marked in the code with a comment of this form:

```text
shortcut: {{grenze}}, {{wann-hochstufen}}
```

Such a comment documents a decision and is not a defect in itself. Likewise,
no savings or improvement figures are claimed
without a measured baseline to support them.

## 10. Terms

- **Orchestrator** (= project lead): distributes and routes, writes only
  `AGENTS.md`, the codemap files, the bus store `.bus/**` and maintains
  `backlog/` via the backlog CLI (see [AGENTS.md](../AGENTS.md)).
- **Role:** area of responsibility (e.g. `governance`, `smith`).
- **Subagent:** executing instance of a role.
- **Vote:** gate comment in the task, written by the checking agent.
- **Milestone:** `M<number>`, e.g. `M1`.

## Anti-goals

The undertaking has failed, even if the code runs, if:

- the human has to give the same information several times because it was not
  documented,
- tasks without acceptance criteria exist,
- tests were adapted to the implementation afterwards,
- decisions exist only in chat,
- an agent wrote outside its authority,
- the result cannot be started without the human,
- nobody can prove why a technology was chosen.

## Gate manipulation

Inadmissible and a red incident:

- loosening, skipping or running tests with changed thresholds,
- adding coverage exceptions without a documented decision,
- using evidence from another run or state,
- bypassing hooks with `--no-verify` (exception only on express instruction of
  the human, documented),
- claiming a check vote without recording it in the task,
- setting one's own task status,
- installing skills or tools without an entry.

**Consequence:** red incident. Work stops, escalation to the human.
