# Threat model

[README](../README.md) → [docs/index.md](index.md) → **threat-model.md**

Skeleton for a project's threat model from this template. The guidance text
and the placeholder `{{…}}` are replaced by the project-specific information;
the section structure is retained. This document covers every component from
[architecture.md](architecture.md) (criterion AB4.3 in [abnahme.md](abnahme.md)).

## 1. Purpose and system boundary

This document names the architecture's threats and their countermeasures. It
defines what is inside the model and what is not:

- **In the model:** `{{im-modell}}` – all components, data flows and trust
  boundaries from [architecture.md](architecture.md).
- **Not in the model:** `{{nicht-im-modell}}` – explicitly excluded areas with
  justification.

The system boundary follows the architecture in
[architecture.md](architecture.md); if that changes, this model changes with
it (see Section 9).

## 2. Assets

Values of the project `Verteilter-Taschenrechner-Golang` that must be
protected, for example:

- Secrets and credentials: `{{secrets}}`
- Data in the database: `{{db-daten}}`
- Messages in the message queue: `{{mq-nachrichten}}`
- Agent and permission configuration: `{{agenten-konfiguration}}`
- Build and CI environment: `{{build-ci}}`
- User data: `{{nutzerdaten}}`

For each asset, its protection need and the place where it is processed are
documented: `{{asset-schutzbedarf}}`.

## 3. Actors and attacker model

Considered actors, for example:

- unauthenticated user
- authenticated user
- malicious or misguided agent
- compromised third-party skill
- insider
- supply chain (dependencies, tools, artifacts)
- local attacker

For each actor, access, capabilities and assumptions are recorded:
`{{akteur-annahmen}}`.

## 4. Data flow diagram with trust boundaries

The data flow diagram is in [architecture.md](architecture.md) and is
referenced from here; it is not duplicated.

Trust boundaries, for example:

- browser
- reverse proxy
- app network
- database (DB)
- message queue (MQ)
- OTel collector
- agent runtime
- hooks/CI
- agent bus

Add project-specific boundaries: `{{trust-boundaries}}`. For every data flow
across a boundary, direction, data type and protective measure at the boundary
are documented: `{{datenfluss-schutz}}`.

## 5. Component list

Every component from [architecture.md](architecture.md) must appear here; a
missing one is a finding according to AB4.3 in
[abnahme.md](abnahme.md).

| Component | Responsibility | In [architecture.md](architecture.md) |
| --- | --- | --- |
| `{{komponente}}` | `{{verantwortung}}` | `{{referenz}}` |

## 6. Threats per component (STRIDE)

STRIDE categories, spelled out:

- **S**poofing – pretending to be another identity
- **T**ampering – manipulation of data
- **R**epudiation – denying an action
- **I**nformation disclosure – exposing information
- **D**enial of service – availability attack
- **E**levation of privilege – gaining higher rights

Note: if the system contains personal data, LINDDUN is a useful complement to
STRIDE.

The IDs `T1`, `T2`, … are stable and never reused; an ID designates exactly one
threat and can be referenced in findings and tasks. The column `Target type/Target`
names one of the types component, data flow, zone/boundary or overall system
with the concrete name, for example `Data flow: {{datenfluss}}`. The reference
points to the backlog task or the finding that addresses the threat; the
column `Countermeasure` refers to the IDs of the following "Countermeasures"
table.

| ID | Component | Target type/Target | STRIDE | Threat | Impact | Countermeasure | Triage | Justification | Status | Reference |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `T1` | `{{komponente}}` | `{{zieltyp}}: {{ziel}}` | `{{stride-kategorie}}` | `{{bedrohung}}` | `{{auswirkung}}` | `{{C-ID}}` | `{{triage}}` | `{{begruendung}}` | `{{status}}` | `{{finding-oder-task}}` |

### Countermeasures

The IDs `C1`, `C2`, … are stable and never reused; they can be referenced in
findings and tasks. A measure may name several threats, and a threat may have
several measures. The `Type` is `preventive` (prevents the threat), `detective`
(detects it) or `corrective` (remediates it). The `Status` is `planned`,
`implemented`, `verified` or `waived`.

| ID | Threat (Tx) | Measure | Type | Status | Owner | Evidence |
| --- | --- | --- | --- | --- | --- | --- |
| `C1` | `T1` | `{{massnahme}}` | `{{art}}` | `{{status}}` | `{{owner}}` | `{{nachweis}}` |

Status values:

- `handled` – countermeasure implemented and evidenced
- `accepted` – risk consciously accepted (see Section 7)
- `open` – no countermeasure implemented yet

Triage values:

- `open` – decision still pending
- `accept` – risk consciously accepted
- `mitigate` – reduce through a countermeasure
- `delegate` – transfer responsibility to another area
- `eliminate` – remove the threat by removing the attack surface

The `Justification` is mandatory as soon as the triage is `accept`,
`delegate` or `eliminate`.

## 7. Residual risks and accepted risks

For each accepted risk, justification, impact and responsible person are
documented. The `Residual assessment` is `low`, `medium` or `high`; the
`Decision` is `accept`, `transfer`, `avoid` or `mitigate`. The `Review date`
defines until when the decision is reviewed again.

| Risk | Residual assessment | Decision | Justification | Responsible | Review date | Reference |
| --- | --- | --- | --- | --- | --- | --- |
| `{{restrisiko}}` | `{{restbewertung}}` | `{{entscheidung}}` | `{{begruendung}}` | `{{verantwortlicher}}` | `{{review-datum}}` | `{{referenz}}` |

## 8. Assumptions

Accepted risks often rest on assumptions; this table makes the assumptions
visible so that their loss can be recognized and reassessed.

| Assumption | Validity | Impact if lost | Owner |
| --- | --- | --- | --- |
| `{{annahme}}` | `{{gueltigkeit}}` | `{{auswirkung-bei-wegfall}}` | `{{owner}}` |

## 9. Maintenance

This document is updated with every architecture or data flow change, at the
latest when components, trust boundaries or assets in
[architecture.md](architecture.md) change. On every change, check:

- Does every component from [architecture.md](architecture.md) appear in
  Section 5?
- Are new threats included and assessed in Section 6?
- Are residual risks in Section 7 justified, owned and given a review date?
- Are the assumptions in Section 8 still valid, and is their impact if lost
  documented?
