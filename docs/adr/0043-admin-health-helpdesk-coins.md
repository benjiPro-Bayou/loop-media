# ADR 0043: Incidents and system health on the admin Overview; coins in the help desk

- Status: Accepted 2026-12-13 (part of building "Not built yet in the
  apps"; defaults chosen under Sol's standing mandate)
- Related: ADR 0011 (alerts and runbooks), ADR 0025 (logs), ADR 0029
  (help desk), ADR 0034 (coins)

## Context

The admin Overview showed only the Trust & Safety queue: incidents and
system health lived in Prometheus and Alertmanager, which staff cannot
reach. The help desk API already served a customer's coins
(`GET /helpdesk/requesters/{id}/coins`), but the portal never called it.

## Decision

- **`GET /admin/health`** (admin or moderator role, like the Overview's
  queue numbers; no step-up, it shows no personal data). core-api reads
  Prometheus's HTTP API (`LOOP_PROMETHEUS_URL`): alerts that are firing or
  pending become incidents (name, severity, summary, runbook, since),
  firing first; scrape targets become "metrics: <job>" components. It also
  runs its own checks with a 2 second timeout each: database, event bus
  (JetStream account), event relay (unsent outbox rows; degraded when the
  oldest waits over a minute), dead letters (degraded when any are open),
  search (red is down; yellow is normal on one node) and object storage.
  Results are cached for 10 seconds so many open Overviews cost one check.
  When Prometheus does not answer, `monitoring` is false and only
  core-api's checks are shown.
- **Admin Overview** shows an Incidents card and a System health table
  under the queue charts, refreshed with them every 30 seconds.
- **Help desk customer panel** shows the customer's coins (balance,
  purchases, wallet history) behind a "Show coins" button, because each
  look is written to the audit log and should be deliberate.

## Consequences

- Prometheus must be reachable from core-api (compose: `prometheus:9090`;
  Helm: `platform.prometheusURL`). Alertmanager silences are not shown;
  an alert silenced there still appears while it fires.

## Open questions

- OQ-HL1: Should incidents be acknowledged from the portal (Alertmanager
  silences), and who may do it?
