---
id: TASK-7.1
title: '[test] Property and fuzz tests for calc'
status: Done
assignee:
  - '@prover'
created_date: '2026-12-21 00:25'
updated_date: '2026-12-21 00:33'
labels: []
milestone: m-4
dependencies: []
parent_task_id: TASK-7
type: task
ordinal: 60000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Go-Fuzzing FuzzEvaluate in internal/calc – keine Panics, kanonisches Ausgabeformat, Vorzeichen/Truncation-Eigenschaften, Operandenlänge ≤ 100, Kommutativität von +/*, a-b und a/b konsistent.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Fuzzziele laufen 30s ohne Fund, go test ./internal/calc/ grün.
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: backlog
created: 2026-12-21 00:33
---
PR #53/#54, Fuzz 8.2M Execs ohne Crasher, FR-Audit 7 covered/3 partial, Body-Limit 64 KiB
---
<!-- COMMENTS:END -->
