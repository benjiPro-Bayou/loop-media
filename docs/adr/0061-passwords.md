# ADR 0061: Changing and resetting passwords

- Status: Accepted
- Date: 2026-12-22
- Builds on: ADR 0020 (Keycloak sign-up), ADR 0030 (mail relay), ADR 0052 (phone sign-up), ADR 0053 (Google)
- Asked for by Sol on 22 Dec 2026 ("change password")

## Decision

1. **Loop never handles passwords.** "Change password" in the phone app and
   on the web starts a normal sign-in request with Keycloak's
   `kc_action=UPDATE_PASSWORD`. Keycloak asks for the current sign-in again
   when it is old, applies the realm's password policy, offers to sign out
   other devices, and sends the user back to the same screen with
   `kc_action_status`. No new API and no password in Loop's logs or code.
2. **People without a password** (phone or Google sign-up) use the same
   page to set their first one.
3. **The phone app keeps the new session** it gets back, because the change
   can end the old one. If the browser was signed in as someone else, the
   app drops that session and says the password was not changed, instead of
   switching accounts.
4. **"Forgot password?"** is on for the realm: Keycloak emails a link that
   works for 30 minutes. It resets the password only. Keycloak's default
   flow would also reset the second factor, so that step is turned off:
   access to a mailbox must not be enough to get into a staff account.

## Consequences

- Development mail goes to Mailpit (http://localhost:8025). In production
  the realm needs a real mail server (`smtpServer`) before the link works.
- Anyone without an email address on their account cannot use the link.

## Open questions

- OQ-PW1: a reset by SMS code for people who signed up with a phone number.
