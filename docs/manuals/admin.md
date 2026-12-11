# Admin portal: connectors

http://localhost:3001 on the development stack. For users with the `admin`
role. Sign-in needs a one-time code, as for the finance portal.

Connectors describe how Loop talks to outside services: banks, mobile
money, SMS and identity checks (KYC). Today you can register connectors and
save draft versions of their settings. Testing, approving and activating a
version, and running the connector, are not built yet.

## Create a connector

1. Select **New connector**.
2. Enter a **Name** (unique, up to 120 characters, for example "Bank A
   payouts") and choose the **Kind**: Bank, Mobile money, SMS or KYC.
3. Select **Create connector**. It appears in the list with no active
   version.

## Add a draft version

1. In the connector's row, select **Add draft version**.
2. Enter the **Base URL**. It must start with `https://`.
3. Under **Settings**, add non-secret values as key and value pairs (for
   example `timeout_seconds` = `20`).
4. Under **Secret references**, add where each secret lives in Vault, never
   the secret itself, in the form `vault:kv/connectors/bank-a#client_secret`.
5. Select **Save draft**. Versions are numbered 1, 2, 3 and so on.

The portal and the API refuse a draft if a setting looks like a secret
(for example a key named `client_secret` or `password`), if a secret
reference is not a `vault:` path, or if the URL is not HTTPS. Ask the
security engineer to put the actual secret into Vault at the path you
reference.

Every new connector and draft version is written to the audit log with
your user ID.

## Logs

**Logs** (under Platform) searches the logs of every service for the last
24 hours (ADR 0025). The development stack keeps 7 days; production keeps
what the cluster's Loki keeps.

1. Pick a **Time range**, a **Level** and, optionally, one or more
   **Services**. No service ticked means all of them.
2. **Contains** keeps lines with that text; **Leave out** drops lines with
   it (for example `/healthz`). **Request ID** finds every line for one
   request: the `instance` value (`req_...`) in an error response.
3. Select **Run**. The chart shows how many lines matched over the range;
   the table shows the newest 100. Select a message to see the whole line;
   **Load older** goes further back.
4. **Live tail** re-runs the search every 5 seconds until you turn it off.

Only administrators can search logs, with a recent MFA sign-in. Searches
are structured: the portal never sends a raw query to the log store.
Logs can contain personal data, so do not copy them outside the portal.

## Dead letters

**Dead letters** (under Platform) lists events a background consumer gave
up on after 20 tries, for example a notification that could not be
written while the database was down (ADR 0027).

1. Read the **Error** and open the event to see its body. **Logs** shows
   more about the failure.
2. Fix the cause first. Then select **Replay**: the event goes again to
   that consumer only. Consumers ignore events they have already handled,
   so a replay never doubles anything. If it fails again, it comes back
   to the list.
3. **Dismiss** closes an event that no longer matters, without replaying
   it.

Filter by **Status** to see replayed or dismissed events. Both actions
need a recent MFA sign-in and are written to the audit trail.

## Roles & access

**Roles & access** (under Platform) shows and changes who can do what in
the staff portals (ADR 0026). You need the admin role and a recent MFA
sign-in.

- **Permission matrix**: what each role can do. It mirrors the checks the
  API makes, so it is read-only; a change is a code change.
- **Staff**: everyone with a staff role. Select a role pill to remove it
  (with a reason). The person is signed out everywhere at once.
- **Grant a role**: enter a username, a role and a reason. Moderator,
  support agent, ads ops and staff apply at once. **Admin** and
  **Finance** become an access request that a second administrator must
  approve on **Access requests**; you can reject your own request but not
  approve it. Nobody can change their own roles.
- Someone without an OTP app enrols one at their next sign-in. After
  that, anyone can add a security key (a USB or NFC key, or a passkey on
  their device) in the Keycloak account console under **Signing in**;
  from then on Loop asks for the key instead of an OTP code. If someone
  loses their key, delete it from their user in the Keycloak admin
  console (Credentials) and they sign in with their OTP app again.
- **SSO & security** shows the sign-in and session policy from Keycloak.
  **Wellness safeguards** blurs and greys videos until you hover or focus
  them; it is on by default and the switch applies to this browser.

Every grant, request, rejection and removal is in the **Audit trail**
(`role.*` actions).
