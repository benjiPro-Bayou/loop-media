# ADR 0032: Live events over Server-Sent Events

- Status: Accepted 2026-12-11 (Sol: "implement SSE", after the plan
  "Replace Firebase push with Loop's own socket notifications"; Firebase is
  not needed for release 1)
- Related: ADR 0013 (notifications and messages), ADR 0031 (FCM push, now
  off by default), ADR 0010 (authorization in the service layer)

## Context

The apps poll: the inbox every 20 seconds, an open conversation every
5 seconds. Push through Firebase needs a Google account and a Firebase
project that Loop does not want to depend on. While an app is open, a
connection to our own servers can deliver the same news at once.

Sol compared WebSocket and Server-Sent Events (SSE). Loop only needs the
server-to-app direction: the apps already send messages, likes and chat
through the REST API, where every check (blocks, message requests, filters,
rate limits) lives. SSE is a plain HTTP response, so the gateway, TLS,
Keycloak tokens and rate limits work unchanged.

## Decision

- **Endpoint:** `GET /v1/events` (core-api, contract operation
  `streamEvents`) answers `text/event-stream`. It goes through the same
  middleware as every API call: bearer token, account standing (suspended
  and banned users get 403), rate limit.
- **Frames are hints with IDs only:** `ready` (first event: re-read the
  inbox now), `notification` (`{id, kind}`), `message`
  (`{conversation_id, message_id}`). The app re-reads the item through the
  REST API, so no message text or personal data is in the stream and
  authorization stays in one place. Frames sent while no stream is open are
  not replayed: the next `ready` is the signal to re-read.
- **Who gets what:** the notifications module sends `notification` to the
  owner after it stores the item; the messages module sends `message` to
  both members after the message commits (the sender's other devices
  update too).
- **Fan-out across replicas:** modules call `realtime.Notifier`. The NATS
  notifier publishes on core NATS subject `rt.user.<user id>` (outside the
  LOOP JetStream stream, so nothing is stored); every replica's `Hub`
  subscribes to `rt.user.*` and writes to the streams it holds. No Redis
  or presence table. Delivery is best effort: a failure is logged, never
  returned to the caller.
- **Lifetime and limits:** a comment line every 25 seconds keeps proxies
  from closing the connection; the stream ends at the access token's
  expiry (at most one hour) and the app reconnects with a fresh token, so a
  revoked session stops listening. At most 5 streams per user per replica
  (429 above that). A stream whose client stops reading (32 frames queued)
  is closed; the app reconnects and re-reads. The stream lifts the server's
  30-second write timeout for itself only.
- **Gateway:** NGINX `location = /v1/events` with `proxy_buffering off`
  and a 1-hour read timeout (compose); the Helm chart adds an `api-events`
  ingress with the same annotations. core-api also sends
  `X-Accel-Buffering: no`.
- **Apps:** the web client and the mobile app open one stream after
  sign-in (fetch with the `Authorization` header, never a token in the
  URL), reconnect with backoff, and refresh the inbox, the unread badge and
  open conversations on each event. Polling stays as a slow fallback.
- **Firebase:** the FCM sender (ADR 0031) stays in the code, off by
  default in Helm (`platform.push: false`). The dev stack keeps the
  stand-in so that path stays tested.

## Consequences

- Open apps get activity and messages within about a second, with no
  Google dependency, on Android, iOS and the web.
- Closed apps get nothing until opened; email notices (ADR 0030) still
  cover enforcement outcomes. Alerts for closed apps need FCM/APNs or an
  Android foreground service (open question OQ-RT1).
- Each open app holds one HTTP connection to core-api; NGINX and core-api
  connection limits must allow for the number of concurrently open apps.
- The ZAP API scan leaves `/events` out (its requests would hang until the
  token expires); integration tests cover its authentication, isolation
  between users, limits and expiry, and the smoke test checks it through
  the gateway.

## Open questions

- OQ-RT1: are alerts needed while the app is closed? Options: turn on FCM
  (ADR 0031), an opt-in Android foreground service, or UnifiedPush.
- OQ-RT2: LIVE chat and viewer counts could use the same stream instead of
  polling; not built yet.
