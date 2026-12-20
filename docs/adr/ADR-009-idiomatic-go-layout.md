# ADR-009: Idiomatic Go Layout Instead of the Template's src/

## Date and author

- **Date:** 2026-12-20
- **Author:** mc-chaos

## Task ID

`TASK-1.3`

## Status

`accepted`

## Context

The project guidelines suggest placing source code under `src/**`. Go has its
own strong conventions: the module file sits at the repository root, executables
live under `cmd/<binary>/`, and non-exported packages live under `internal/`. A
decision is needed on which convention wins, because it affects import paths,
build commands and how contributors navigate the repository.

## Decision

The repository follows the idiomatic Go layout: `go.mod` in the root,
executables under `cmd/<binary>/` and shared code under `internal/...`. The
template's `src/` recommendation yields to the language's best practice.

The rationale: deviating from the Go convention would complicate module
resolution, tooling and onboarding for no benefit; the `src/` rule is a
language-neutral default, not a domain requirement.

## Consequences

- Positive: standard Go tooling and import paths work without configuration,
  and Go developers recognize the structure immediately.
- Negative: the layout differs from the general project template, so the
  deviation must be documented (this ADR).
- Risks: a future language-neutral reader might expect `src/`; the ADR and
  [PROJECT.md](../PROJECT.md) explain the choice.

## Alternatives

- `src/` layout as the template suggests — rejected because it is
  non-idiomatic for Go, complicates module and tooling resolution, and offers
  no advantage for this code base.

## References

- [AGENTS.md](../../AGENTS.md) — source placement guideline
- [architecture.md](../architecture.md) — code base overview
- [PROJECT.md](../PROJECT.md) — project structure
