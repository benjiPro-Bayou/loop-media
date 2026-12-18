# ADR 0053: Continue with Google

- Status: Accepted
- Date: 2026-12-18
- Decision D4 of the implementation plan, accepted by Sol on 18 Dec 2026
  (Google now; Apple only when the iPhone app ships, D5)

## Context

The welcome screen already has "Continue with Google" and "Continue with
Apple" buttons that open Keycloak with `kc_idp_hint`, but the realm had
no identity providers, so the buttons fell through to the password page.

## Decision

1. Keycloak brokers Google: identity provider alias `google`, scopes
   `openid email profile`, sync mode IMPORT, the default "first broker
   login" flow. The apps keep sending `kc_idp_hint=google`; core-api sees
   ordinary Loop tokens and needs no change.
2. `trustEmail` is on because Google verifies addresses. An existing Loop
   account with the same email is linked only after the person signs in
   to it once (Keycloak's first-broker-login account linking), so a
   Google account cannot take over a Loop account by itself.
3. The provider is created by `infra/compose/keycloak/init.sh` only when
   the secrets `google-client-id` and `google-client-secret` exist (an
   OAuth web client from Google Cloud console, redirect URI
   `<issuer>/broker/google/endpoint`). Without them the button keeps
   falling back to the password page. Production applies the same
   identity provider to its realm.
4. Apple waits for the iPhone app (D5). The Apple button is now shown
   only on iOS, so Android and web users never meet a button that does
   nothing.

## Consequences

- Google sign-ups have no birth date until the person adds one, so coins
  (18+) and LIVE stay closed to them until then, as for email sign-ups
  that skip it.

## Open questions

- OQ-GO1: Apple identity provider when the iPhone app ships (release 3).
