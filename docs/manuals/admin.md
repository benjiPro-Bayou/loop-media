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
