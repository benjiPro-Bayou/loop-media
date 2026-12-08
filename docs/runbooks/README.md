# Runbooks

One runbook per alert: symptoms, checks, fix, escalation.

There is no monitoring or alerting stack yet (checklist item "Traces show
one request across gateway, service and database"; `infra/observability`
is empty). Until there is, each runbook is triggered by the signal named in
its "Signal" line: a failing container health check, the smoke test, or
`core-api audit-verify`. When alerting is added, give each alert the name
in the first column and link it here.

| Alert name (planned) | Signal today | Runbook |
| --- | --- | --- |
| `CoreAPINotReady` | core-api health check fails; gateway returns 502 | [core-api-not-ready.md](core-api-not-ready.md) |
| `SecretsNotRendered` | vault-agent unhealthy; services stuck in "created" | [vault-sealed-or-secrets-missing.md](vault-sealed-or-secrets-missing.md) |
| `AuditChainBroken` | `core-api audit-verify` exits 1 | [audit-chain-broken.md](audit-chain-broken.md) |
| `LedgerUnbalanced` | Balance query returns rows; payout requests fail with 500 | [ledger-unbalanced.md](ledger-unbalanced.md) |
| `SignInFailing` | Users cannot sign in; 401 on every API call | [sign-in-failing.md](sign-in-failing.md) |
| `UploadsFailing` | Upload start or complete fails; presigned PUT errors | [uploads-failing.md](uploads-failing.md) |

All commands assume the repository root and
`DC="docker compose -f compose.dev.yml"`.

Escalation: first the on-call engineer; then the backend lead (API,
database, ledger) or the platform engineer (Vault, Keycloak, MinIO,
containers); the security engineer for anything in the audit or ledger
runbooks. Names and contact details are for the receiving team to fill in.
