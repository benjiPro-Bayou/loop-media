# ADR 0001: First-release scope and architecture choices (Gate A)

- Status: Accepted (approved by the product owner, 8 December 2026)
- Sources: UI design, architecture canvas, detailed connectors board, project pack

## Context

The UI design, the architecture boards and the project pack disagree in nine
places. Gate A listed them as Q1 to Q9 and the product owner approved the
recommended default for each.

## Decision

| ID | Decision |
| --- | --- |
| Q1 | core-api is a modular monolith plus the deployables in `backend/cmd`. The revised microservices board is the later target; modules are shaped so they can be extracted. |
| Q2 | Live streaming is in scope as its own phase (3b). |
| Q3 | Shop and commerce are out of the first release. |
| Q4 | Finance covers payouts, reconciliation and the coins and gifts ledger. Card collection, chargebacks, FX and tax filings are open questions. |
| Q5 | Ops Hub support desk maps to helpdesk-portal and ads ops to business-portal. Releases, flags, workforce and incidents are out. |
| Q6 | Service-to-service calls use gRPC; contracts live in `backend/api/proto/`. |
| Q7 | NGINX ingress is the API gateway (D-04). |
| Q8 | CI runs on GitHub Actions; Harbor and Argo CD handle on-premises delivery. |
| Q9 | The plan is 27 weeks; ClickHouse stays out of the local stack until its phase. |

Folder changes P1 to P10 were approved with it: the `platform/` contents sit at
the repository root, each module has its own database schema, and migrations and
queries have one folder per module.

## Consequences

Out-of-scope surfaces are tracked as open questions OQ-08 and OQ-09 in the plan.
