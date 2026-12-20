# ADR-010: Robot Framework and Playwright for Acceptance Tests Only

## Date and author

- **Date:** 2026-12-20
- **Author:** mc-chaos

## Task ID

`TASK-1.3`

## Status

`accepted`

## Context

The project needs fast unit and integration tests during development and a
small number of end-to-end checks that exercise the real browser flow. Two test
tools are available: Go's built-in testing and Robot Framework with the Browser
Library (Playwright). A decision is needed on where each is used so that the
suite stays fast, precise and maintainable.

## Decision

Robot Framework with the Browser Library (Playwright) is used only for
acceptance/E2E tests, located under `tests/acceptance/`. Unit and integration
tests are written with `go test`, including property-based tests for
arithmetic.

The rationale: `go test` gives fast, precise feedback close to the code, while
a real browser flow can only be checked by a browser automation tool; keeping
the two levels separate avoids duplicating coverage.

## Consequences

- Positive: fast inner-loop tests, a small and meaningful E2E set, and clear
  failure localization.
- Negative: two test toolchains must be maintained, and E2E runs are slower.
- Risks: E2E tests can be flaky; they are limited to a few critical flows.

## Alternatives

- Only `go test` — rejected because it cannot exercise the actual browser and
  UI flow.
- Robot Framework for unit and API tests too — rejected because it is slower,
  localizes failures less precisely, and would duplicate what `go test` does
  better.

## References

- [SPECS.md](../SPECS.md) — NFR-008
- [testing.md](../testing.md) — test levels and selection
- [robotframework-atdd.md](../robotframework-atdd.md) — Robot Framework usage
