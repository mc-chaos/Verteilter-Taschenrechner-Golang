# ADR-007: Anonymous First, Rauthy Authentication in M10

## Date and author

- **Date:** 2026-12-20
- **Author:** mc-chaos

## Task ID

`TASK-1.3`

## Status

`superseded by ADR-013`

## Context

Early milestones should stay small, yet the finished system needs per-user
history and an administrator role. A decision is needed on when and how
authentication is introduced, and where accounts live.

## Decision

The system starts anonymous: before M10 there is exactly one anonymous owner.
In M10, Rauthy provides authentication via OIDC with PKCE (S256). Roles are
`admin` and `user`, a session cookie protects `/api/*`, and history becomes
per-user. There is no own user table; the identity provider is the account
source, and only the IdP subject and display name are stored.

The rationale: anonymous use keeps the first milestones focused on the
calculation pipeline, and delegating accounts to an IdP avoids storing
credentials at all.

## Consequences

- Positive: small early scope, no password handling, and a standard OIDC flow.
- Negative: the schema and session handling change in M10, which needs a
  forward migration without data loss.
- Risks: misconfigured OIDC or role checks could expose another user's
  history; acceptance tests cover login, roles and per-user isolation.

## Alternatives

- An own `users` table with passwords — rejected because it would mean
  storing and protecting credentials, a security burden the project does not
  need.
- Authentication from the first milestone — rejected because it would delay
  the core calculation milestones.
- Permanently anonymous — rejected because it cannot provide per-user history
  or an admin role.

## References

- [SPECS.md](../SPECS.md) — FR-029, FR-030, NFR-010
- [architecture.md](../architecture.md) — system context
- [PDR-001-integer-calculator.md](../pdr/PDR-001-integer-calculator.md) — product decision
