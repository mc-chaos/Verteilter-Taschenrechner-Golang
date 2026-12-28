---
id: TASK-34.13
title: Rebuild rootless Podman Compose deployment and service configuration
status: To Do
assignee:
  - warden
created_date: '2026-12-28T19:54:30Z'
labels: []
milestone: m-13
dependencies:
  - TASK-34.8
  - TASK-34.9
  - TASK-34.10
  - TASK-34.11
  - TASK-34.12
references:
  - docs/architecture.md#8-deployment-and-operations
  - docs/SPECS.md#4-functional-requirements
  - docs/adr/ADR-006-rootless-podman-compose.md
  - docs/adr/ADR-005-static-webui-nginx.md
  - docs/observability.md#115-collector-pipeline
  - docs/threat-model.md
parent_task_id: TASK-34
type: feature
ordinal: 123000
workflow_history:
  - at: '2026-12-28T19:54:31Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
M13 Restart v2 rebuild step 13: recreate the rootless Podman Compose stack for all services (webui nginx frontend backend operator result-worker history-worker PostgreSQL 16 Redis 7 OTel Collector Rauthy 0.38.4) with pinned images internal networks loopback-only WebUI nginx routing collector pipeline env template and healthchecks per architecture ADR-006 and observability.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 podman-compose.yml defines frontend backend operator result-worker history-worker webui nginx PostgreSQL 16 Redis 7 OTel Collector and Rauthy 0.38.4 with pinned images or local Containerfiles internal networks healthchecks and startup dependencies; only the WebUI port is published on loopback
- [ ] #2 config/ contains nginx configuration routing /api/ to frontend and /auth/login /auth/callback /auth/logout to frontend while /auth/ reaches Rauthy plus service Containerfiles and config/env.example documenting placeholders for all required variables including database credentials session key RAUTHY_* gRPC TLS and OTEL endpoint without secrets
- [ ] #3 services/otel/collector.yaml receives OTLP gRPC 4317 and HTTP 4318 and exports traces metrics and logs via batch and debug or configured otlphttp; all services receive OTEL_EXPORTER_OTLP_ENDPOINT; mount points and volumes for /run/grpc-tls and static webui assets are configured
- [ ] #4 yamllint podman-compose config and nginx configuration checks pass; README and docs updated with startup and configuration instructions; CHANGELOG updated; gates green
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Worktree worktrees/M13/task-34.13-deploy Branch M13/task-34.13-deploy from main. 2. warden implements compose Containerfiles nginx collector env template. 3. Tests/lints compose config yamllint nginx syntax. 4. chronicler docs; gates; PR and merge.
<!-- SECTION:PLAN:END -->
