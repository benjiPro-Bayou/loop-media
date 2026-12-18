# ADR 0052: Phone sign-up by SMS code

- Status: Accepted
- Date: 2026-12-18
- Builds on: ADR 0026 (staff directory through the Keycloak admin API)
- Decision D3 of the implementation plan, accepted by Sol on 18 Dec 2026

## Context

Most people in Ethiopia sign up with a phone number, not an email
address. The sign-up screen had a Phone tab that said "not available yet"
because there was no SMS provider. Keycloak has no built-in SMS sign-up.

## Decision

1. **core-api proves the number, Keycloak keeps the account.**
   `POST /signup/phone/start {phone}` texts a 6-digit code;
   `POST /signup/phone/verify {phone, code, password, first_name,
   last_name}` checks it and creates an enabled Keycloak user through the
   admin API (the ADR 0026 service account, which already has
   `manage-users`). The username is the number in E.164 form
   (`+251911234567`), with user-profile attributes `phone_number` and
   `phone_number_verified=true` (admin-editable only). The app then opens
   the normal Keycloak sign-in with the number filled in, so sign-in,
   password reset policy, brute-force protection and MFA stay Keycloak's.
2. **Outside /v1**, like payment webhooks: the caller has no token. Routed
   by the compose gateway and a Helm ingress on the API host.
3. **Abuse limits.** Codes only to numbers starting with an allowed
   prefix (`LOOP_PHONE_SIGNUP_PREFIXES`, default `+251`) to stop SMS
   pumping; one code per 30 s and 5 per hour per number; 5 wrong guesses
   lock a code; codes expire after 10 minutes; 20 requests per hour per
   client address (Redis, the last `X-Forwarded-For` hop). Only a salted
   SHA-256 of the code is stored (`identity.phone_codes`), purged hourly.
4. **The code is used up only once the account exists**, so a Keycloak
   outage does not cost a code. A number that already has an account gets
   409 only after the code is proven, so start never reveals who is
   signed up.
5. **AfroMessage** (`identity.AfroMessage`, `POST /api/send` with a
   bearer token, identifier id and approved sender name) delivers to Ethio
   Telecom and Safaricom Ethiopia. Development and CI use `FakeSMS`
   (`LOOP_SMS_FAKE=true`), which logs the code. Phone sign-up is on only
   when the staff directory is configured and a sender is set.
6. **Email is no longer required** in the Keycloak user profile, because
   phone accounts have none. Email sign-up still sends the address from
   the app and Keycloak still verifies it.

## Consequences

- Production needs an AfroMessage account with an approved sender name
  (token in Vault `kv/loop/core-api/afromessage`, Helm `platform.sms`)
  and the updated user profile applied to the realm
  (`infra/compose/keycloak/user-profile.json`).
- Password reset for phone accounts goes through support until SMS reset
  exists (OQ-PH1).

## Open questions

- OQ-PH1: password reset by SMS code (a Keycloak required action or the
  same core-api flow).
- OQ-PH2: let existing email accounts add and verify a phone number.
