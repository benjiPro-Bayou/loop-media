# ADR 0029: Alert routing to the on-call email

- Status: Accepted 2026-12-11 (build team, applying the recommended default
  for the alert-routing half of OQ-I1: "Alerts go to the on-call email
  first")
- Related: ADR 0009 (monitoring and alert rules), ADR 0028 (tracing),
  docs/runbooks

## Context

Prometheus evaluates 8 alert rules, each with a runbook, but nobody was
told when one fired. The open-decisions document chose email to the
on-call address before any pager or chat integration.

## Decision

- **Alertmanager** receives Prometheus alerts, groups them by alert name
  and severity (30 s wait, 5 min interval) and emails one receiver,
  `on-call-email`, including a "resolved" mail. Warnings repeat every
  4 hours; critical alerts every hour.
- **Development**: the Compose stack runs Alertmanager (distroless,
  read-only, non-root) and Mailpit, a local mail catcher with a web UI on
  127.0.0.1:8025. Alerts go to `oncall@loop.test`; no mail leaves the
  machine. Since ADR 0030 Mailpit also catches the platform's email
  notices, and requires STARTTLS and a login like a real relay.
- **Production** (and, since ADR 0030, development too):
  `infra/observability/alertmanager/alertmanager.yml.ctmpl`
  is rendered by vault-agent from `secret/loop/alerting` (`smtp_host`,
  `smtp_user`, `smtp_password`, `from`, `oncall_email`), with STARTTLS
  required. The relay and the on-call address are not known yet: they
  come with the company mail service (open decision 8). Nothing secret is
  in the repository.

## Consequences

- An alert reaches a person without anyone watching Prometheus.
- Email depends on the mail relay; if the relay is down, alerts are not
  delivered. A second channel (pager or chat) is the next step.

## Open questions

- OQ-AL1: Who is on call, and which address (a list or a rota tool)?
- OQ-AL2: A second channel for critical alerts (pager, SMS or chat), and
  when?
