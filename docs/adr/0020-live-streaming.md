# ADR 0020: Live streaming, phase 1

- Status: Accepted 2026-12-10 (build team, under the product owner's
  standing instruction to decide technical questions)
- Related: ADR 0011 (server choice, still open on licence and load), Gate A
  Q2 (live is its own phase), design screens G1 Go LIVE, 18 LIVE, W7 LIVE
  and Admin 06 LIVE monitor, ADR 0008 (audit log), ADR 0009 (events)

## Context

Live was the last large feature with no backend. ADR 0011 names
OvenMediaEngine (OME) as the candidate media server, pending a licence
review and a load test. The design has a phone Go LIVE screen (camera
preview, title, topic, who can watch, moderators, comment filter, pinned
products, gifts), a phone and web viewer (stream, host, viewers, chat,
gifts) and a moderators' LIVE monitor (grid of streams with risk score,
Watch / Warn / End, alert feed).

## Decision

- **Media server: OvenMediaEngine v0.21.3** (image pinned by digest), as a
  separate, unmodified service. Ingest is **RTMP** on port 1935; playback
  is **LL-HLS** (fMP4 parts of 0.5 s), video passed through as published
  (no transcoding ladder), audio to AAC. No WebRTC, SRT, OVT or
  thumbnails are enabled. The server can still be swapped (ADR 0011): the
  core-api side is an admission webhook and a "disconnect" call.
- **New module `live`** (schema `live`): streams (title, topic, status
  created → live → ended or stopped, SHA-256 of the stream key, start and
  end times, peak viewers, who stopped it and why), viewer heartbeats and
  chat messages.
- **Stream keys:** `lk_` plus 24 random bytes, shown once to the creator.
  Only the hash is stored. A key is single-use: it works for one stream,
  and once that stream ends or is stopped it is refused. One open stream
  per creator; a new setup retires an unused one.
- **Admission webhook:** OME asks core-api about every RTMP publish
  (`POST /internal/live/admission` on core-api's private listener, the same
  one as `/metrics`; never routed by the gateway or ingress). Requests are
  signed by OME with HMAC-SHA1 (`X-OME-Signature`) using a key from Vault;
  unsigned or wrongly signed calls get 401. An unknown, used or stopped key
  is refused. An admitted publish is renamed to the stream ID, so keys
  never appear in playback URLs. When the encoder disconnects, the stream
  ends. `live.started` and `live.ended` events go to the outbox.
- **Stop:** moderators (role `moderator`, step-up MFA, audited as
  `live.stopped`) and creators (their own stream) end a stream; core-api
  then calls OME's REST API (token from Vault) to drop the encoder.
- **API:** `/live/streams` (list LIVE now, create, mine, get, end, watch
  heartbeat, chat list and send) and `/moderation/live` (monitor figures)
  plus `/moderation/live/{id}/stop`. Chat is 1 to 200 characters, only
  while LIVE, at most 5 messages per 10 s per person (422 otherwise).
  Viewers count as watching for 30 s after their last heartbeat.
- **Clients:** there is no realtime channel yet, so screens poll (stream
  and heartbeat every 15 s, chat every 3 s).
  - Phone G1 Go LIVE creates the stream and shows the RTMP server and the
    stream key (hidden until asked, copy buttons) for OBS or any RTMP
    encoder, then LIVE status, viewers and End LIVE.
  - Phone 18 and web W7 LIVE play the stream (hls.js in low-latency mode;
    native HLS only without Media Source Extensions, because Chrome's
    built-in HLS does not parse LL-HLS), with host, Follow, viewers, chat
    and Share. The web has a "LIVE now" list.
  - Admin 06 LIVE monitor: every LIVE stream as a tile with viewers, Watch
    (inline player) and End (reason required), plus live count, streams
    ended by moderators in the last hour and the latest stops.
- **Development stack:** service `ome` in compose. Its configuration
  (`infra/compose/ome/Server.xml.ctmpl`) is rendered by the Vault agent
  with the webhook key and API token, so no secret is in the repository,
  an image or an environment variable. It runs as a non-root user with a
  read-only root filesystem and no capabilities (the upstream image is not
  distroless; recorded as a deviation). The gateway serves
  `/live/app/<id>/…` read-only. `infra/compose/dev-encoder.sh` is a test
  encoder (ffmpeg test pattern) used by the smoke test and e2e tests.
- **Kubernetes:** OME runs in the `media` namespace like ClamAV, operated
  by the platform team from the same configuration. The chart wires
  core-api (`platform.live*` values, Vault path `kv/data/loop/core-api/live`
  with `webhook_secret` and `api_token`, shared with OME) and a
  NetworkPolicy that lets only the `media` namespace reach core-api's
  private port. Leaving `platform.liveIngestURL` empty turns LIVE off
  (Go LIVE then answers "LIVE isn't available").

## Consequences

- Creators can go LIVE from an encoder, viewers can watch with a few
  seconds of delay and chat, and moderators can watch and stop streams with
  an audit trail. The smoke test and three e2e tests (admin, phone, web)
  publish a real stream end to end.
- Not built, and left out of the screens rather than shown as fake:
  - publishing straight from the phone camera (built for Android in
    phase 2, ADR 0040; iOS still uses an external encoder);
  - gifts and coin balances (coins purchase is open, Gate A Q4);
  - friends-only streams, LIVE moderators assigned by the creator, comment
    keyword filters;
  - the monitor's risk score, flags, Warn action and region filter (no
    classifier or warning workflow exists); reports on a live stream;
  - follower notifications when someone goes LIVE (the `live.started`
    event is published for a later consumer);
  - recording and replays; weekly ranks; pinned products (Shop is out).
- OME logs the publish URL, which contains the stream key. Keys are
  single-use, so a logged key cannot start a new stream, but logs are still
  treated as sensitive.
- Plain RTMP sends the stream key unencrypted. Acceptable on the
  development stack; production needs RTMPS or SRT (OQ-L2).

## Open questions

- OQ-L1: OME licence (AGPL-3.0) and the load test on target hardware
  (ADR 0011 items 1 and 2) are still open before production use.
- OQ-L2 (answered 2026-12-11, see "RTMPS ingest" below): Production ingest: RTMPS (TLS at a TCP load balancer or OME's own
  TLS port) or SRT with a passphrase? Which hostname and certificate?
- OQ-L3 (answered 2026-12-13, ADR 0040): Publishing from the phone: which
  encoder (WebRTC/WHIP to OME, or an RTMP library), and on which devices?
  Android publishes RTMPS with its own encoder and the look applied.
- OQ-L4: Who can go LIVE: everyone, or only accounts over an age or
  follower threshold, as many platforms require? Default applied
  (2026-12-11, open decisions doc), see "Eligibility and followers-only
  streams" below.
- OQ-L5: Gifts during LIVE: coin packs, prices, the creator's share and
  how they post to the ledger (depends on Gate A Q4).
- OQ-L6: Recording: keep LIVE streams as replays, for how long, and do
  moderators need recordings as evidence?

## Eligibility and followers-only streams (2026-12-11)

- **Who can go LIVE (OQ-L4 default):** 18 or older, an account at least
  30 days old, and no strike that still counts (90 days, not voided).
  `GET /live/eligibility` returns the reasons (`age_unknown`, `under_age`,
  `account_too_new`, `active_strike`); `POST /live/streams` refuses with
  422 `live-not-eligible`. No follower minimum.
- **Date of birth:** a new optional Keycloak user-profile attribute
  `birthdate` (YYYY-MM-DD), asked at sign-up and editable in the account
  console, sent as the OIDC `birthdate` claim in web, mobile and CLI access
  tokens (protocol mapper added by keycloak-init). core-api reads it into
  `authz.Principal.BirthDate`; it is not stored by core-api. Without it,
  the reason is `age_unknown`.
- **Account age** uses `users.users.created_at`; `LOOP_LIVE_MIN_ACCOUNT_AGE`
  (default 720h) is 0 in the development stack, where users are new.
- **Followers-only streams:** `followers_only` on create. The stream is
  still listed (without a playlist URL); reading, watching and chat are 403
  for anyone but the creator, their followers and moderators.
- **Playback tickets:** for a followers-only stream, the playlist URL in a
  single-stream response carries `u`, `e` and `t` query parameters: an
  HMAC-SHA256 over stream, viewer and expiry (10 minutes) with a key derived
  from the webhook secret. OME's admission webhook now also covers LL-HLS
  playback (`<Publishers>llhls</Publishers>`); core-api admits public
  streams and refuses a followers-only stream without a valid ticket, so a
  guessed playlist URL does not play. A ticket only opens a session; it is
  not re-checked while the session lasts.

## RTMPS ingest (2026-12-11)

OQ-L2 default from the open-decisions doc: RTMPS, with TLS ended at the TCP
load balancer, on host `live.<domain>`.

- **Production:** the TCP load balancer listens on 443 with the
  `live.<domain>` certificate and forwards plain RTMP to OME's 1935 on the
  private network. `platform.liveIngestURL` (Helm) is
  `rtmps://live.<domain>:443/app`. OME's RTMP port is never exposed
  directly. The certificate and its key belong to the load balancer, not to
  any Loop image; until Sol's real domain and certificate exist, the chart
  value is a placeholder.
- **Development stack:** a `live-tls` service (unprivileged NGINX, `stream`
  module) plays the load balancer: it listens on `127.0.0.1:1936` and
  forwards to `ome:1935`. Its certificate (CN `localhost`, SAN `live-tls`)
  comes from the development Vault PKI through vault-agent, like the Redis
  and NATS certificates; the CA is `secrets/live-tls/ca.crt`. Host port 1935
  is no longer published. `LOOP_LIVE_INGEST_URL` is
  `rtmps://localhost:1936/app`, and the test encoder publishes over RTMPS.
- **OBS on the development stack:** OBS checks the certificate, so import
  the development CA into the operating system's trust store, or use the
  `ffmpeg` test encoder (`infra/compose/dev-encoder.sh`).
- The smoke test checks the RTMPS URL, verifies the certificate against the
  development CA, and publishes through it.
