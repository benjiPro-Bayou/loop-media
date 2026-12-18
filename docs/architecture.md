# System architecture and data flow

Audience: everyone. This describes what is built and running today (8
December 2026). The target architecture is the "Short-Video Platform
Architecture" canvas in the project; where today differs from it, the
difference is stated.

## Shape

Loop is a **modular monolith** first (ADR 0001): one Go service, `core-api`,
holds the domain modules. Each module owns one PostgreSQL schema and exposes
only a Go `Service` interface; no module reads another module's tables. An
architecture test enforces both rules (`backend/test/architecture`). The
modules are shaped so they can later be split into the services named in
`backend/cmd/` (feed-service, media-worker, payments-ledger and others),
talking gRPC east-west.

```mermaid
flowchart LR
  subgraph Clients
    W[Web client<br/>Next.js :3000]
    M[Mobile app<br/>Expo]
    A[Admin portal<br/>:3001]
    F[Finance portal<br/>:3002]
    H[Help desk portal<br/>:3003]
    B[Business portal<br/>:3004]
  end
  W & M & A & F & H & B -->|HTTPS /v1, Bearer JWT| G[NGINX gateway :8080]
  W & M -->|presigned PUT| S3[(MinIO :9000<br/>bucket quarantine)]
  G -->|/v1, /healthz| C[core-api]
  G -->|/auth| K[Keycloak<br/>realm loop]
  G -->|/docs, /openapi via auth_request| O[oauth2-proxy] --> C
  C --> P[(PostgreSQL<br/>one schema per module)]
  C --> R[(Redis<br/>rate limits)]
  C -->|presign, size check| S3
  C -.JWKS.-> K
  C -->|outbox relay, TLS| N[(NATS JetStream<br/>stream LOOP)]
  N -->|consumers notifications, search-indexer| C
  C -->|index, query| OS[(OpenSearch<br/>users and videos)]
  N -->|video.uploaded| MW[media-worker<br/>ClamAV + FFmpeg]
  MW -->|media.transcoded / rejected| N
  MW -->|HLS, thumbnails| S3
  E[RTMPS encoder<br/>OBS] -->|RTMPS 443, stream key<br/>TLS ends at the load balancer| L[OvenMediaEngine]
  L -->|admission webhook, signed| C
  C -->|stop: REST API| L
  G -->|/live/app LL-HLS| L
  V[Vault + agent] -.secret files.-> C & P & R & S3 & K & O & L
```

## Modules in core-api

| Module | Schema | What it does today |
| --- | --- | --- |
| users | `users` | Profile created on first call from the Keycloak subject (`GET /v1/users/me`) |
| content | `content` | Upload tickets (presigned PUT to MinIO, type and size enforced), upload completion, publishing from media-worker results, video lookup with playback URLs |
| feed | (reads content through its Service) | Cursor-paged feed of published videos |
| social | `social` | Comments, follows, blocks, likes, saves, profile and video counts |
| moderation | `moderation` | Reports from users; moderator queue and decisions (ADR 0012); account standing (restrict, suspend, ban, strikes), enforced per request (ADR 0022); appeals with second review (ADR 0023); automated rules screening captions, comments and DMs (ADR 0024) |
| notifications | `notifications` | Activity (follows, likes, comments, report outcomes), filled from JetStream (ADR 0013) |
| messages | `messages` | One-to-one direct messages (ADR 0013) |
| search | (none; OpenSearch indexes) | People and video search, indexed from events (ADR 0014) |
| payments | `payments` | Double-entry ledger; payout request and approval (maker-checker, step-up MFA, Idempotency-Key) |
| live | `live` | LIVE streams: one-time stream keys, admission of encoders, viewers, chat, moderator stop (ADR 0020) |
| analytics | `analytics` | Creator analytics: views and profile views reported by the apps, likes, comments and follows counted from events, overview per period (ADR 0021) |
| integrations | `integrations` | Connector registry and draft versions; secrets only as Vault references |
| identity | `identity` | Staff roles: permission matrix, grants and removals through Keycloak's admin API, access requests for admin and finance that need a second admin (ADR 0026) |
| audit | `audit` | Append-only, hash-chained log of staff actions (ADR 0008) |
| platform | `platform` | Shared: outbox and its relay to NATS, idempotency keys, HTTP middleware, auth, config, secrets |

Push notifications go through Firebase Cloud Messaging (ADR 0031); LIVE chat and battles are polled by the apps.

## Main flows

**Sign-in.** Clients use OpenID Connect authorization code with PKCE against
Keycloak realm `loop`. Access tokens live 10 minutes; refresh tokens rotate
on every use. Staff portals and `/docs` ask for `acr=mfa` (OTP). core-api
validates every token against Keycloak's JWKS (issuer, audience `core-api`,
expiry) and checks roles and step-up age in the service layer.

**Upload.** The client calls `POST /v1/videos/uploads` with type and size.
core-api records a video in state `awaiting_upload` and returns a presigned PUT
URL for the `quarantine` bucket. The client uploads straight to MinIO, then
calls `POST /v1/videos/{id}/complete`; core-api checks the stored object's
size and moves the video to `uploaded` and writes `video.uploaded` to the
outbox. media-worker scans the original with ClamAV, transcodes it to HLS
(1080p, 720p and 360p, never upscaled) with a thumbnail, and reports `media.transcoded` or
`media.rejected`; core-api then publishes the video (with `playback` URLs)
or marks it rejected and tells the creator (ADR 0015).

**Feed and comments.** `GET /v1/feed` returns published videos with a
cursor. Comments are created with an Idempotency-Key and listed with a
cursor.

**Payout.** A finance user with fresh MFA requests a payout
(`POST /v1/payouts`, Idempotency-Key required). In one transaction core-api
locks the payee's account, checks the balance, writes the payout, a balanced
journal entry (payee liability to payouts in transit), an outbox event and
an audit row. A second finance user approves it; the requester cannot.
Sending money to a bank is not built (bank connectors, R-01).

**LIVE.** A creator starts a stream (`POST /v1/live/streams`) and gets the
RTMP server and a one-time stream key for their encoder. When the encoder
connects, OvenMediaEngine asks core-api's admission webhook (signed with a
key from Vault); core-api checks the key, marks the stream LIVE, writes
`live.started` and renames the stream to its ID. Viewers play LL-HLS
through the gateway, send heartbeats and chat. Ending the stream (creator,
moderator or encoder disconnect) writes `live.ended`; a stop drops the
encoder through OvenMediaEngine's REST API (ADR 0020).

**Analytics.** The apps report a view when a viewer leaves a video
(`POST /v1/videos/{id}/views`, at most one per viewer, video and 30
minutes) and a profile view when a profile opens. The `analytics` consumer
counts likes, comments and follows from JetStream. Creators read their own
figures from `GET /v1/analytics/overview`. Raw views are deleted after 90
days (ADR 0021).

**Events.** Every business write that others need writes an outbox row in
the same transaction (`platform.outbox`); the relay publishes them to NATS
JetStream (ADR 0013). media-worker, which has no database, publishes its
results to JetStream directly. Consumers are idempotent. An event that
still fails after 20 tries becomes a dead letter, which administrators can
see and replay to that one consumer from the admin portal (ADR 0027).

## Communication matrix

Only the gateway, MinIO and the three web apps listen on the host, and only
on 127.0.0.1. Everything else is on the private compose network.

| From | To | Protocol, port | Purpose | Authentication |
| --- | --- | --- | --- | --- |
| Browser, mobile app | gateway | HTTP 8080 (HTTPS in production) | API, sign-in, docs | Bearer JWT; Keycloak session |
| Browser, mobile app | MinIO | HTTP 9000 | Upload video bytes | Presigned URL (15 minutes) |
| Browser | web client, portals | HTTP 3000 to 3004 | Static and server-rendered UI | None (public assets) |
| gateway | core-api | HTTP 8080 | `/v1`, `/healthz`, `/docs`, `/openapi` | Passes the JWT through |
| gateway | Keycloak | HTTP 8080 | `/auth` | None |
| gateway | oauth2-proxy | HTTP 4180 | `auth_request` for docs | Session cookie |
| gateway | MinIO | HTTP 9000 | `/media/videos/` (published HLS, thumbnails), GET only | None (unguessable folder; no listing) |
| core-api | PostgreSQL | TCP 5432 | Data | Role `loop_app` (no DDL) |
| migrate | PostgreSQL | TCP 5432 | Schema changes | Role `loop_migrator` |
| core-api | Redis | TLS 6379 | Rate limits | ACL user `core-api`, CA from Vault PKI |
| core-api | MinIO | HTTP 9000 | Presign, object size | User `core-api`, upload bucket only |
| core-api | Keycloak | HTTP 8080 | JWKS | None |
| core-api | Keycloak | HTTP 8080 | Admin API: read users, change realm-role mappings (ADR 0026) | Client credentials of `core-api-directory`, secret from Vault |
| core-api, media-worker | NATS | TLS 4222 | Events (JetStream) | Own user each; media-worker publishes `loop.media.>` only |
| Encoder (OBS) | OvenMediaEngine | RTMPS 443 (TLS ends at the TCP load balancer; RTMP 1935 inside) | Publish a LIVE stream | One-time stream key, checked by core-api |
| gateway | OvenMediaEngine | HTTP 3333 | `/live/app/` LL-HLS playback, GET only | None (stream IDs; admitted streams only) |
| OvenMediaEngine | core-api | HTTP 9090 (private listener) | Admission webhook | HMAC-SHA1 signature, key from Vault |
| core-api | OvenMediaEngine | HTTP 8081 | Stop a stream | API token from Vault |
| media-worker | ClamAV | TCP 3310 | Scan uploads (INSTREAM) | Private network only |
| media-worker | MinIO | HTTP 9000 | Read quarantine; write media, originals, restricted | User `media-worker` |
| Vault agent | Vault | HTTP 8200 | Render secret files | AppRole |
| Every service | secrets volume | file | Read its own folder | Read-only mount |

Production changes this: TLS everywhere, Linkerd mTLS between pods, NGINX
ingress on RKE2 and Ceph RGW in place of MinIO, Vault HA with the agent
injector (ADR 0055, manifests in `infra/k8s/platform`).

## Data classification

| Class | Where it lives | Examples | Handling today |
| --- | --- | --- | --- |
| Secret | Vault (`secret/loop/*`), rendered files | Database passwords, client secrets, S3 keys, Redis TLS key | Never in code, images or environment; each service sees only its own folder; smoke test checks container configs |
| Financial | `payments` schema | Accounts, journal entries, postings, payouts | Append-only ledger enforced by triggers; balanced-entry check; maker-checker; audit rows |
| Personal | Keycloak; `users.users` | Email, password hash, OTP secret (Keycloak); handle, display name (Loop) | Loop stores no email or password; IDs elsewhere are Keycloak subjects |
| User content | MinIO `quarantine`; `content`, `social` | Video files, captions, comments | Uploads land in quarantine; media-worker scans them with ClamAV and only clean, transcoded files reach `media` (ADR 0015) |
| Audit | `audit.events` | Actor, action, subject, amounts | Append-only, hash-chained, `loop_app` may only read and append |
| Operational | `platform` schema, logs | Outbox, idempotency keys, JSON logs | Unhandled errors are logged with the request ID; the client gets a problem+json body without internals. Container logs go to Loki (Alloy in the development stack) and administrators search them in the admin portal (ADR 0025); there is no tracing pipeline yet |

Retention per class is not decided yet (risk R-05, open question OQ-H1).
