# ADR-006: Rootless Podman and Compose on a Single Host

## Date and author

- **Date:** 2026-12-20
- **Author:** mc-chaos

## Task ID

`TASK-1.3`

## Status

`accepted`

## Context

The stack of nginx, Go services, PostgreSQL, Redis, an OTel Collector and later
Rauthy must run reproducibly on one Linux machine without requiring root. A
decision is needed on the container runtime, the orchestration and the network
exposure.

## Decision

Deployment uses rootless Podman with Compose on a single host. Only the WebUI
is published, and only on the loopback interface. All other services communicate over internal container networks. Container images are pinned to
explicit versions.

The rationale: rootless containers reduce the blast radius of a compromise,
Compose is sufficient for a single host, and publishing only the WebUI keeps
the attack surface minimal.

## Consequences

- Positive: reproducible, least-privilege deployment with a single exposed
  port.
- Negative: single-host operation has no availability guarantee, and
  rootless networking has some host-specific quirks.
- Risks: image drift. Pinned images and the documented compose file contain
  it.

## Alternatives

- Docker with the rootful daemon — rejected because the daemon runs as root by
  default, which contradicts the least-privilege goal.
- Running locally without containers — rejected because it would require
  host-installed PostgreSQL, Redis and collector versions and would not be
  reproducible across machines.

## References

- [SPECS.md](../SPECS.md) — FR-033, NFR-006, NFR-007
- [architecture.md](../architecture.md) — deployment and operations
- [PROJECT.md](../PROJECT.md) — assumptions on the target environment
