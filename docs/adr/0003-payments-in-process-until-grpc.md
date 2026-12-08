# ADR 0003: Payments run inside core-api until the gRPC split

- Status: Accepted for Gate C

## Context

The architecture puts the ledger in a separate payments-ledger service,
called by core-api over gRPC (Q6). The gRPC contracts and the Linkerd mesh
arrive in sprints S4 and S8.

## Decision

Until then, `internal/payments` is wired into core-api in process, behind its
`payments.Service` interface. The module owns its own schema and nothing else
reads it, so moving it behind gRPC in `cmd/payments-ledger` changes only the
wiring, not the module or the API contract.

## Consequences

The payout endpoints are served by core-api for now. The split is a task in
sprint S8.
