---
id: TASK-20
title: Project-start hook misses completed milestones
status: Done
assignee: []
created_date: '2026-12-24 21:03'
updated_date: '2026-12-24 21:04'
labels: []
dependencies: []
priority: high
type: bug
ordinal: 95000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
070-project-start runs backlog milestone list --plain without --show-completed, so it fails once all milestones are completed/archived. Fix: include completed milestones.
<!-- SECTION:DESCRIPTION:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-24 21:04
---
Fixed in PR #128: project-start check now uses backlog milestone list --plain --show-completed; hook run exits 0.
---
<!-- COMMENTS:END -->
