# ADR-005: Static WebUI Behind nginx

## Date and author

- **Date:** 2026-12-20
- **Author:** mc-chaos

## Task ID

`TASK-1.3`

## Status

`accepted`

## Context

The user interface must be simple to serve, easy to internationalize and
cleanly separated from the Go services. A decision is needed on how the UI is
rendered and delivered, and how it talks to the frontend.

## Decision

The WebUI is a set of static assets (HTML, CSS, JavaScript) served by nginx.
nginx also proxies `/api/*` to the frontend over REST/JSON. The UI is
bilingual: English by default with a German toggle, and the project name is
shown in the header. The language choice is kept in the browser and survives a
reload.

The rationale: static assets need no server-side rendering, nginx provides a
fast, cacheable edge, and the REST/JSON boundary keeps the UI independent of
the Go frontend's internals.

## Consequences

- Positive: a thin, portable UI, fast static delivery, and a clear
  separation between presentation and service logic.
- Negative: all dynamic behavior lives in client-side JavaScript, and
  internationalization must be maintained on the client.
- Risks: client-side state can drift from server state; polling with explicit
  timeout states keeps the UI honest.

## Alternatives

- Go server-side templates — rejected because it couples the UI to the
  frontend binary and loses the clean static-serving and caching model.
- A SPA framework (for example React or Angular) — rejected because the
  build toolchain and dependency weight are disproportionate to a small
  calculator UI.

## References

- [SPECS.md](../SPECS.md) — FR-032, FR-036, NFR-009
- [architecture.md](../architecture.md) — containers/components
- [PROJECT.md](../PROJECT.md) — technology stack
