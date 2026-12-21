# M7 Acceptance Report (TASK-9.5)

- **Role:** governance
- **Date:** 2026-12-21
- **Revision:** `84c6282`
- **Command:** `scripts/acceptance.sh --degraded`
- **Exit code:** 0
- **Raw logs:** `.tmp/acceptance-20261221-025000/` (ignored by git, not
  versioned)
- **Reference:** [testing.md](../testing.md), [abnahme.md](../abnahme.md)

## 1. Preconditions

- The stack from `podman-compose.yml` runs; the environment file for
  `podman-compose` exists (default `.tmp/smoke-env`, template
  `config/env.example`).
- Short history intervals so the retention prune is observable:
  `HISTORY_KEEP=5` and `HISTORY_INTERVAL=2s`. `HISTORY_KEEP` must stay below
  the API limit of 10 (`GET /api/history`), otherwise the retention suite
  skips itself.
- Robot tooling from `config/robot/`; the Playwright browser is installed.

## 2. Result per run

| Run | PASS | FAIL | SKIP | Result |
|-----|------|------|------|--------|
| Normal (all suites, standard profile) | 15 | 0 | 2 | green |
| Degraded – timeout (`RESULT_WAIT=0s`, `FRONTEND_RESULT_STREAM=no-results`) | 1 | 0 | 1 | green |
| Degraded – overload (`BACKEND_MAX_CONCURRENT=0`) | 1 | 0 | 1 | green |

Executed suites: `tests/acceptance/api.robot`, `webui.robot`, `soap.robot`,
`degraded.robot` and `retention.robot`. The per-suite detail is in the Robot
reports under the log directory above.

## 3. Skipped tests

The two SKIPs of the normal run are the two degraded cases; each runs only in
its dedicated degraded profile:

- `Timeout is shown` (`degraded.robot`) – skipped unless `RESULT_WAIT=0s` and
  `FRONTEND_RESULT_STREAM=no-results` are set. Passed in the timeout profile.
- `Overload is shown` (`degraded.robot`) – skipped unless
  `BACKEND_MAX_CONCURRENT=0` is set. Passed in the overload profile.

## 4. Retention

`Retention löscht Einträge jenseits von HISTORY_KEEP` passed with
`HISTORY_KEEP=5` and `HISTORY_INTERVAL=2s`: after twelve calculations
`GET /api/history` returns only the newest five entries, newest first.

## 5. Evidence

The raw logs (Robot `log.html`, `report.html`, `output.xml`, stack logs) are
under `.tmp/acceptance-20261221-025000/`. That directory is git-ignored and
disappears after a clone; this file is the permanent, versioned summary. See
[testing.md, Section 9](../testing.md#9-tests-in-the-gate-and-evidence) for the
evidence rules.
