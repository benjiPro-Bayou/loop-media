# Architecture decision records

One record per decision. The decisions log in the project pack (section 3)
lists the same decisions by D-number; this table links the two.

| ADR | Title | Status | Decisions log |
| --- | --- | --- | --- |
| [0001](0001-gate-a-scope-decisions.md) | First-release scope and architecture choices (Gate A) | Accepted | D-04 (NGINX ingress), D-05 (ClickHouse deferred), D-06 (modular monolith first) |
| [0002](0002-openapi-31-with-oapi-codegen.md) | OpenAPI 3.1 source with a generated 3.0 build for code generation | Accepted | D-08 |
| [0003](0003-payments-in-process-until-grpc.md) | Payments run inside core-api until the gRPC split | Accepted | (Gate C) |
| [0004](0004-rate-limits-and-cors.md) | Per-user rate limits in Redis, CORS allowlist per portal | Accepted | D-07 |
| [0005](0005-api-docs-and-contract-tests.md) | Staff-only API docs, house Spectral rules, Schemathesis in CI | Accepted | (Gate E) |
| [0006](0006-development-stack.md) | Development stack in Docker Compose, secrets from Vault | Accepted | (Gate F); open questions OQ-F1, OQ-F2 |
| [0007](0007-frontends.md) | Frontends on one generated client, screens the API supports | Accepted | D-09 |
| [0008](0008-security-sprint.md) | Token rotation, CI security gates and the audit log | Accepted | (Gate H); open questions OQ-H1 to OQ-H3 |

## Decisions without their own record yet

| Decisions log | Decision | Why there is no ADR |
| --- | --- | --- |
| D-01 | NATS JetStream as the event bus, not Kafka | Fixed by the brief's stack. In use through the transactional outbox (`platform.outbox`); the relay that publishes to NATS is not built yet. Write the ADR with the relay sprint, including stream and retention settings. |
| D-02 | Social graph in PostgreSQL and Redis, not Neo4j | Still Proposed. No follow graph is built yet. |
| D-03 | OvenMediaEngine for live streaming | Still Open: waits for a load test and a licence review. |

## How to add one

Copy the shape of an existing record: title, status, context, decision,
consequences, open questions. Number it next in sequence, add a row above,
and add or update the matching D-number in the project pack.
