---
id: TASK-16
title: 'WebUI: Login-Zustand sichtbar und bedienbar machen'
status: Done
assignee:
  - warden
created_date: '2026-12-21 17:49'
updated_date: '2026-12-21 17:53'
labels: []
milestone: m-11
dependencies: []
modified_files:
  - webui/index.html
  - webui/styles.css
  - webui/app.js
  - tests/acceptance/webui.robot
type: feature
ordinal: 83000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Die WebUI zeigt bisher keinen Anmeldezustand. GET /api/session liefert 401 ohne Session-Cookie und 200 mit sub, name und role. Ein dezenter Login-Bereich im Masthead soll Anmelden (Link auf /auth/login) bzw. Name, Rolle und Abmelden (Link auf /auth/logout) zeigen, zweisprachig EN/DE, ohne neue Abhängigkeit. Anonymes Rechnen bleibt unverändert möglich.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Nicht eingeloggt: Link/Button Sign in führt zu /auth/login; 401 von /api/session ist kein Fehler-UI
- [ ] #2 Eingeloggt: Name (E-Mail) und Rolle werden angezeigt, Sign out führt zu /auth/logout
- [ ] #3 Zustand wird beim Laden über GET /api/session ermittelt und ist zweisprachig EN/DE
- [ ] #4 Anonymes Rechnen bleibt möglich; nach Login zeigt der Verlauf den per-User-Stand
- [ ] #5 WebUI-Abnahmetest deckt Login-Link und Zustand ab; HTML/JS-Syntax und Tests geprüft
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Login-Bereich im Masthead: GET /api/session, 401=anonym ohne Fehler-UI, Name+Rolle+Sign out bei 200, pageshow(persisted) laedt Session und Verlauf neu. Pruefungen: node --check=0, HTML-Parser=0, Robot webui.robot 5/5 gruen (Exit 0).
<!-- SECTION:NOTES:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-21 17:53
---
WebUI shows login state; Robot webui.robot 5/5 green; PR #87 (c23a210)
---
<!-- COMMENTS:END -->
