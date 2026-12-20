---
id: TASK-3
title: '[question] Q41 WebUI asset location and write scope'
status: Done
assignee:
  - Mensch
created_date: '2026-12-20 20:32'
updated_date: '2026-12-20 21:53'
labels: []
dependencies: []
type: task
ordinal: 18000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Der Hook 060-role-write-scope kennt keinen Pfad für statische WebUI-Dateien (HTML/CSS/JS); nginx soll sie laut docs/architecture.md ausliefern; Optionen: A) webui/ im Repo — nginx mountet — Pfadliste einer Rolle per Governance-PR erweitern (Empfehlung); B) internal/webui/ mit go:embed im Frontend-Binary; C) anderer Pfad. Antwort wird im Task vermerkt.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Antwort auf Q41 ist im Task vermerkt
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-20 21:53
---
Answered: nginx serves the static assets; they live in webui/ and nginx mounts that directory. Write scope extended accordingly.
---
<!-- COMMENTS:END -->
