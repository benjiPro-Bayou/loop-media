# ADR 0016: Admin portal Trust & Safety and audit trail

- Status: Accepted 2026-12-09 (build team, under the product owner's
  standing instruction to decide technical questions)
- Related: design board "Loop Admin" (screens 01 Overview, 02 Abuse
  reports, 03 Case review, 12 Audit trail), ADR 0008 (audit log), ADR 0012
  (moderation)

## Context

The moderation API (ADR 0012) had a queue and a decision endpoint but no
screen: moderators could only use it with curl. The admin portal showed
connectors only. The design puts Trust & Safety in the admin portal
(Overview, Abuse reports, Case review, Appeals, Rules, LIVE monitor) next to
the platform pages (Users, Content, Logs, Audit trail, Roles). The help desk
portal is the separate "Support desk" board (customer tickets).

## Decision

- **The admin portal serves two roles.** Users with `moderator` see Trust &
  Safety; users with `admin` see Platform (audit trail, connectors). The
  portal admits either role; core-api still checks the role and step-up MFA
  on every call.
- **New read endpoints** (moderator, step-up): `GET /moderation/stats`
  (open, past the review target, received and decided in 24 hours, hourly
  series, median time to decision, open by reason), `GET
  /moderation/reports/{id}`, and `GET /moderation/targets/{id}/reports`
  (every report on one target, for the breakdown and history).
- **Audit trail** (admin, step-up): `GET /admin/audit`, newest first,
  filtered by action or subject, read by `audit.Trail` in the audit
  package. Rows show their chain hash; `core-api audit-verify` still checks
  the chain.
- **Review target: 4 hours** from report to decision, from the design
  ("Target: actioned within 4h"); `moderation.SLA`.
- **Case review plays the reported video** with the same HLS player as the
  web client; the static server's CSP gains `LOOP_MEDIA_SRC` (img, media
  and connect sources) for the portal that needs it.
- **Contract:** free-text fields the server trims (comment and message
  bodies, report reason, search query) now state in the contract that they
  must contain a non-whitespace character.

## Consequences

- Moderators can work the queue end to end in a browser; every decision
  stays audited and notifies the reporter.
- Parts of the design wait for services that do not exist yet and are not
  shown rather than faked: risk scores and "auto-actioned by ML", case
  assignment and "claim next 10", prior strikes, "apply to matching
  videos", incidents and system health on the overview (Prometheus and
  Alertmanager hold those today), Appeals, Rules, LIVE monitor, Users,
  Content, Logs and Roles.

## Open questions

- OQ-T1: Is 4 hours the review target for every policy, or does it differ
  by severity (for example child safety at 1 hour)?
- OQ-T2: Case assignment (claim, reassign) and risk scoring: which comes
  first, and is an ML scorer in scope?
- OQ-T3: Strikes and appeals: what counts as a strike, after how many does
  an account get restricted, and who reviews appeals?
