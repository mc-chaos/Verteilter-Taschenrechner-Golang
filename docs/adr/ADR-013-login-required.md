# ADR-013: Login Required, No Anonymous Use

## Date and author

- **Date:** 2026-12-21
- **Author:** governance (Documenter)

## Task ID

`TASK-17`

## Status

`accepted`

## Context

ADR-007 decided that the system starts anonymous, with exactly one anonymous
owner before M10, and that Rauthy authentication arrives in M10. The human has
since decided that the calculator is only usable with a Rauthy login. PR #89
already enforces a session for `/api/*` except `/api/health`, so the code no
longer matches the anonymous-first decision.

A decision is needed on the access model: whether anonymous callers keep an
owner identity, which routes stay open, and what the WebUI and the tests do.

## Decision

Login is mandatory. Every caller must be authenticated through Rauthy before
using the calculator.

- **Authentication:** OIDC with PKCE (S256), as described in ADR-007. The
  session is carried in the cookie `calc_session`.
- **Roles:** `admin` and `user`. History is per user.
- **Open routes:** only `/api/health` and the authentication/discovery routes
  (login, callback, logout and the OIDC discovery document). All other
  `/api/*` routes require a valid session. PR #89 implements this.
- **No anonymous owner:** there is no shared owner identity for unauthenticated
  callers in the API. Calculations are stored under the logged-in user.
- **WebUI:** shows a login gate instead of the calculator until a session
  exists.

This record **supersedes ADR-007** for the access model. The authentication
mechanics of ADR-007 (OIDC PKCE S256, roles, IdP as the account source) stay
valid.

## Consequences

- Positive: one access model instead of an anonymous phase plus a later
  migration, no shared owner identity, and history is per user from the start.
- Negative: local development and manual checks need a running Rauthy and a
  session; tests must log in instead of calling the API anonymously.
- Risks: a route added without the session middleware would be reachable
  without login. Mitigated by tests that call each route without a session and
  expect `401`, and by keeping the open-route list explicit.
- Tests: acceptance tests cover login, role checks, per-user history and the
  WebUI login gate; API tests cover the unauthenticated `401` for protected
  routes and the open health route.

## Alternatives

- Keep anonymous-first and add login only in M10 (ADR-007) — rejected by the
  human's decision; the product is not meant for anonymous use.
- Keep an anonymous owner for unauthenticated callers next to logged-in users
  — rejected because it keeps two ownership models and a shared identity.
- Basic authentication with an own user table — rejected as in ADR-007; the
  IdP remains the only account source.

## References

- [ADR-007](ADR-007-anonymous-first-rauthy-m10.md) — superseded by this record
- [SPECS.md](../SPECS.md) — FR-014, FR-029 (superseded), FR-030
- [architecture.md](../architecture.md) — system context
