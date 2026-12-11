# ADR 0031: Push notifications through Firebase Cloud Messaging

- Status: Accepted 2026-12-11, off by default since ADR 0032 (build team, applying decision 7 of the open
  decisions doc: "Firebase Cloud Messaging for Android, which can also
  carry iOS later. Use company-owned Google and Apple developer accounts,
  with the server key in Vault." Sol asked for test credentials until the
  company Firebase project exists.)
- Related: ADR 0013 (notifications, OQ-N1), ADR 0030 (email notices,
  `notifications.deliveries`), ADR 0027 (dead letters)

## Context

The apps poll for activity. Without push, a creator learns about a
comment, a support reply or an enforcement action only when they open the
app.

## Decision

- **Devices:** `PUT /push/devices/{device_id}` stores the install's FCM
  registration token for the signed-in user; `DELETE` removes it at
  sign-out (only the owner's; anything else is a no-op, so the call leaks
  nothing). `device_id` is a UUID the app generates once per install. A
  device signed in by another user moves to them; a token moves to the
  newest install that registers it; a user keeps at most 10 devices (the
  least recently registered goes). Table `notifications.push_devices`
  (migration notifications 00007).
- **What is pushed:** the same events as in-app activity (follows, likes,
  comments, report outcomes, rejected uploads, support replies, account
  actions, removed videos, appeal outcomes). Texts name no other user,
  because a lock screen is not private; the data payload (`kind` and the
  related ids) lets the app open the right screen. Direct messages are
  not pushed yet.
- **Consumer:** `push-notices`, a durable JetStream consumer created with
  deliver-new (`events.Options{NewOnly: true}`), so turning push on sends
  nothing for old events. One claim per event in `notifications.deliveries`
  (channel `push`); tokens FCM reports as UNREGISTERED (or malformed) are
  deleted; any other failure releases the claim and the event is retried,
  then dead-lettered.
- **Transport:** `internal/platform/push` calls the FCM HTTP v1 API
  (`/v1/projects/{project}/messages:send`). It signs an RS256 JWT with the
  service account's key, exchanges it at the account's `token_uri` for an
  OAuth token (cached, refreshed 5 minutes early) and sends with high
  Android priority. No Google SDK is needed.
- **Configuration:** `LOOP_FCM_CREDENTIALS_FILE` (the service-account JSON
  from Vault; empty turns push off), `LOOP_FCM_URL` (default
  `https://fcm.googleapis.com`).
- **Development stack:** `dev-fcm` (built from `backend/cmd/dev-fcm`, image
  `loop/dev-fcm`, never deployed) stands in for Google: it verifies the
  signed token request against the test service account's certificate,
  answers like FCM (tokens starting `unregistered-` get UNREGISTERED), and
  keeps sent pushes in memory (`GET http://localhost:4004/messages`).
  vault-bootstrap creates the test service account once: an RSA key and
  certificate from the development PKI (`secret/loop/fcm-dev`);
  vault-agent renders `core-api/fcm-credentials.json` with `token_uri`
  pointing at dev-fcm.
- **Production (Helm):** `platform.push: true` renders
  `vault.fcmPath` (key `service_account`: the JSON key file downloaded
  from the Firebase project's service accounts page) to
  `/vault/secrets/fcm-credentials.json`, and adds an egress policy for
  HTTPS to public addresses (`platform.pushEgressCIDR`), since FCM and
  Google's token endpoint are on the internet.

## Consequences

- Activity reaches devices within seconds once the app registers a token.
- The mobile app does not register yet: getting an FCM token on Android
  needs the company Firebase project's `google-services.json` in the app
  build (and `expo-notifications`). That is the next step once the
  project exists; until then the server side is tested with dev-fcm.
- A device that misses a push still sees the item in Activity.
- If several devices are registered and one fails with a temporary error,
  the retry can push the event again to the others.

## Open questions

- OQ-P1: The company Firebase project (owner, project ID) and Apple
  developer account for iOS (APNs key uploaded to Firebase).
- OQ-P2: Push for direct messages and message requests, and per-kind
  opt-outs in Settings (today Settings are device-only).
- OQ-P3: Should production reach Google through an egress proxy instead
  of a public-address network policy?
