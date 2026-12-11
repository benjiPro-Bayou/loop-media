# ADR 0030: Email notices through an SMTP relay

- Status: Accepted 2026-12-11 (build team, applying decision 8 of the open
  decisions doc: "An SMTP relay through the company's mail service,
  credentials in Vault. Use it for enforcement and appeal notices first;
  support by email comes in phase 2." Sol asked for test credentials until
  the real relay exists.)
- Related: ADR 0013 (notifications), ADR 0022 (OQ-U1), ADR 0023 (OQ-AP4),
  ADR 0017 (OQ-D4), ADR 0029 (alert routing)

## Context

Users learned about strikes, suspensions, removed videos and appeal
outcomes only in the app. A banned user cannot open the app, so in-app
notices alone do not reach them.

## Decision

- **What is emailed:** the events `account.actioned` (strike, restrict,
  suspend, ban, reinstate), `content.removed` and `appeal.decided`
  (upheld, overturned). Everything else stays in-app. Texts are plain,
  name the reason given by the moderator, point to Account status in the
  app, and say that replies are not read.
- **Consumer:** core-api runs a durable JetStream consumer,
  `email-notices`, next to `notifications`. Addresses come from Keycloak
  through the directory service account (ADR 0026); core-api does not
  store them. Users without an address are skipped.
- **Exactly one email per event:** a row in `notifications.deliveries`
  (event id, channel) is claimed before sending; a redelivered event finds
  it and sends nothing. A failed send releases the row and returns an
  error, so JetStream retries and, after the retries, dead-letters it
  (ADR 0027). Rows are purged with notifications after 90 days.
- **Only new events:** the consumer is created with JetStream's
  deliver-new policy (`events.Options{NewOnly: true}`), so adding it, or
  adding email to an existing installation, does not email anyone about
  events already in the stream.
- **Transport:** `internal/platform/mail` speaks SMTP with STARTTLS
  required (TLS 1.2 or later) and PLAIN authentication, one connection per
  message, 30 s timeout. Headers cannot carry line breaks; the body is
  quoted-printable UTF-8 with `Auto-Submitted: auto-generated`.
- **Configuration:** `LOOP_SMTP_ADDR` (empty turns email off),
  `LOOP_SMTP_USER`, `LOOP_SMTP_PASSWORD_FILE`, `LOOP_SMTP_FROM`,
  `LOOP_SMTP_CA_FILE` (development only). Email also needs the directory
  (`LOOP_KEYCLOAK_ADMIN_URL`).
- **Development stack:** Mailpit plays the company relay: STARTTLS
  required (certificate from the development Vault PKI) and a login
  (`loop-mail`, random password generated into `secret/loop/smtp` by
  vault-bootstrap). It delivers nothing; read mail at
  http://localhost:8025. Alertmanager now renders its configuration from
  the same template as production
  (`infra/observability/alertmanager/alertmanager.yml.ctmpl`, values in
  `secret/loop/alerting`) and logs in to Mailpit too.
- **Production (Helm):** `platform.smtpAddr`, `smtpUser`, `smtpFrom`, and
  `smtpCIDR` for the egress network policy; the password from
  `vault.smtpPath`. The values in the chart are placeholders until the
  company relay exists. To switch: put the relay's login in Vault, set
  the four values, and roll core-api.

## Consequences

- Banned and suspended users are told by email as well as in the app.
- Email depends on the relay; a relay outage delays notices (retries,
  then dead letters an admin can replay) but loses none.
- Keycloak's own email (password reset, email verification) is not
  turned on by this record; it needs the same relay and a product
  decision.

## Open questions

- OQ-E1: The company relay's host, port, login and sender address
  (`no-reply@<domain>`), and SPF/DKIM/DMARC for that domain.
- OQ-E2: Should Keycloak send password-reset and verification email
  through the same relay?
