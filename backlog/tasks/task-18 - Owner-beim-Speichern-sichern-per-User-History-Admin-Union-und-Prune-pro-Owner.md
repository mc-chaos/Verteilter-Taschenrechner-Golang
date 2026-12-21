---
id: TASK-18
title: >-
  Owner beim Speichern sichern: per-User-History, Admin-Union und Prune pro
  Owner
status: Done
assignee: []
created_date: '2026-12-21 20:07'
updated_date: '2026-12-21 20:25'
labels: []
dependencies: []
type: bug
ordinal: 85000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Befund: Backend speichert Calculation ohne OwnerSub/OwnerName (owner_sub leer), daher ist HistoryForOwner fuer User leer. AdminHistory kollabiert per row_number rank=1 auf eine Zeile pro Owner statt Union der neuesten 10 pro Owner (max 30). Prune haelt global die neuesten HISTORY_KEEP statt pro Owner. Rote Go-Tests in internal/store/store_test.go und internal/frontend/owner_test.go; Log .tmp/red-history.log.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Ein Auftrag einer Session wird mit OwnerSub/OwnerName gespeichert
- [ ] #2 HistoryForOwner liefert nur Zeilen des Owners
- [ ] #3 AdminHistory liefert Union ueber Owner, Limit 30, keine rank=1-Kollabierung
- [ ] #4 Prune behaelt pro Owner die neuesten 10
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-21 20:12
---
PR #105 (https://github.com/mc-chaos/Verteilter-Taschenrechner-Golang/pull/105) gemerged nach main. Commits: fd88ecb (smith, fix/history owner), 4defef5 (prover, tests). go test ./... gruen.
---

author: fast-generic
created: 2026-12-21 20:25
---
E2E: user sees 3 own entries (10 after prune), admin union visible; admin API limit fixed to 30 (PR #107). 10 legacy rows without owner remain from earlier runs.
---
<!-- COMMENTS:END -->
