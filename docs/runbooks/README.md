# Runbooks

One runbook per alert: symptoms, checks, fix, escalation.

Prometheus (in the Compose stack, no host port) scrapes core-api's private
metrics listener and evaluates the rules in
`infra/observability/prometheus/alerts.yml`; each rule's `runbook`
annotation points here. The rules have unit tests
(`bash infra/observability/test-alerts.sh`, also in CI). Firing alerts go
to Alertmanager, which mails the on-call address (ADR 0029): critical
alerts repeat every hour, warnings every 4 hours, and a "resolved" mail
follows. In the Compose stack the mail lands in Mailpit
(http://localhost:8025); nothing leaves the machine. You can also list
firing alerts with
`$DC exec prometheus /bin/promtool query instant http://localhost:9090 ALERTS`.

| Alert | Fires when | Runbook |
| --- | --- | --- |
| `CoreAPINotReady` | core-api cannot be scraped for 2 minutes | [core-api-not-ready.md](core-api-not-ready.md) |
| `CoreAPIHighErrorRate` | more than 5% of requests return 5xx for 5 minutes | [core-api-not-ready.md](core-api-not-ready.md) |
| `CoreAPIHighLatency` | p95 latency above 500 ms for 10 minutes | [core-api-not-ready.md](core-api-not-ready.md) |
| `SignInFailing` | more than half of API calls are 401 for 5 minutes | [sign-in-failing.md](sign-in-failing.md) |
| `UploadsFailing` | upload start or complete fails with 5xx for 10 minutes | [uploads-failing.md](uploads-failing.md) |
| `AuditChainBroken` | the 5-minute audit verification finds a broken chain | [audit-chain-broken.md](audit-chain-broken.md) |
| `AuditChainNotVerified` | no successful audit verification for 30 minutes | [audit-chain-broken.md](audit-chain-broken.md) |
| `LedgerUnbalanced` | any journal entry does not sum to zero | [ledger-unbalanced.md](ledger-unbalanced.md) |
| (no alert yet) | vault-agent unhealthy; services stuck in "created" | [vault-sealed-or-secrets-missing.md](vault-sealed-or-secrets-missing.md) |

All commands assume the repository root and
`DC="docker compose -f compose.dev.yml"`.

Escalation: first the on-call engineer; then the backend lead (API,
database, ledger) or the platform engineer (Vault, Keycloak, MinIO,
containers); the security engineer for anything in the audit or ledger
runbooks. Names and contact details are for the receiving team to fill in.
