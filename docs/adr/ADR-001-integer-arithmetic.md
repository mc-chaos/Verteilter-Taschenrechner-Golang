# ADR-001: Integer Arithmetic with math/big

## Date and author

- **Date:** 2026-12-20
- **Author:** mc-chaos

## Task ID

`TASK-1.3`

## Status

`accepted`

## Context

The calculator must produce exact results for operands that can exceed the
64-bit range, and its behavior must be unambiguous enough to test against an
independent reference implementation. A decision is needed on the numeric
model, the supported syntax, the operand limit, the handling of zero and the
rounding rule for division, because these choices shape the API contract, the
error codes and every downstream service.

## Decision

Arithmetic uses Go's standard `math/big` integer type with arbitrary
precision. An expression has exactly two operands and one operator from
`+ - * /`. Each operand is limited to 100 digits, excluding the sign.
Operand `0` is invalid, including as a divisor. Division truncates toward
zero (`7/2 = 3`, `-7/2 = -3`). Negative and zero results are valid.

The rationale: `math/big` is part of the Go standard library, needs no
dependency and gives exact results without a rounding contract. Truncation
toward zero matches Go's own integer division and is easy to specify and test.

## Consequences

- Positive: exact results, a small and fully testable contract, no external
  dependency, and a truncation rule that mirrors Go semantics.
- Negative: arbitrary precision needs input bounds; the 100-digit limit and
  the 64 KiB request limit are the mitigating guards.
- Risks: an unbounded operand could exhaust memory or CPU; the operand limit
  and request size limit contain this.

## Alternatives

- Decimal arithmetic with an explicit rounding contract (as in Python's
  `decimal` or Rust's `rust_decimal`) — rejected because a rounding contract
  adds specification and test surface without serving the reference purpose,
  and the domain only needs integers.
- Floating-point arithmetic — rejected because it loses precision for large
  integers and would make exactness impossible to guarantee.

## References

- [SPECS.md](../SPECS.md) — FR-001 to FR-008, NFR-001
- [PDR-001-integer-calculator.md](../pdr/PDR-001-integer-calculator.md) — product decision
- [architecture.md](../architecture.md) — component overview
