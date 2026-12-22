# Deployment guide

Audience: operations. How to start Loop on a clean machine with Docker
Compose, what every setting means, and what is missing for Kubernetes.

## 1. Local and single-host: Docker Compose

### Requirements

- Linux or macOS with Docker Engine 24+ and Compose v2.27+ (Compose must
  support `additional_contexts` and volume `subpath`).
- 4 CPU, 10 GB RAM, 15 GB disk. OpenSearch wants 1 GB and ClamAV about 1.5 GB; media-worker uses up to 6 GB of memory-backed scratch space while transcoding a large upload.
- Outbound access to Docker Hub, gcr.io and the Go module proxy for the
  first build (MinIO, mc and oauth2-proxy are compiled from pinned source).
- Ports 1936, 3000 to 3004, 8080 and 9000 free on 127.0.0.1.

### Start

```sh
git clone https://github.com/benjiPro-Bayou/loop-media.git && cd loop-media
docker compose -f compose.dev.yml up -d --build --wait
bash infra/compose/smoke-test.sh      # needs curl and jq; ends with "smoke test passed"
```

The first build takes 5 to 15 minutes. `--wait` returns when every
container is healthy and the one-shot jobs (Vault bootstrap, migrate, MinIO
and Keycloak setup) have finished. Start order is handled by
`depends_on`: Vault, Vault bootstrap, Vault agent, then the data stores,
migrate, Keycloak setup, core-api, oauth2-proxy, gateway and the web apps.

### Check

| Check | Expect |
| --- | --- |
| `docker compose -f compose.dev.yml ps` | Every long-running service `healthy`; one-shot jobs exited 0 |
| `curl -s localhost:8080/healthz` | 200 |
| http://localhost:3000 | Web client; sign in as `creator` |
| http://localhost:3001, :3002, :3003, :3004 | Admin, finance, help desk and business portals; OTP enrolment at first staff sign-in |
| `docker compose -f compose.dev.yml exec core-api /core-api audit-verify` | `audit chain intact` |
| `bash infra/compose/dev-encoder.sh start <stream key>` | Test LIVE encoder (key from Go LIVE or `POST /v1/live/streams`); the stream turns LIVE; `stop` ends it |
| `docker compose -f compose.dev.yml exec core-api /core-api search-reindex` | `search-reindex queued` with counts (rebuilds search after a restore) |

Development user passwords:
`docker compose -f compose.dev.yml exec vault-agent cat /secrets/keycloak-init/<user>-password`
for `creator`, `staff`, `finance`, `finance-approver`, and `admin-user` for
`admin`.

### Stop, reset, upgrade

| Task | Command |
| --- | --- |
| Stop, keep data | `docker compose -f compose.dev.yml down` |
| Start again | `docker compose -f compose.dev.yml up -d --wait` |
| Wipe everything, secrets included | `docker compose -f compose.dev.yml down -v` |
| Upgrade to a new commit | `git pull`, then `up -d --build --wait`; `migrate` applies new migrations before core-api starts |
| Back up and restore | [backup-and-restore.md](backup-and-restore.md) |

### Building images on their own

```sh
docker build --target core-api -t loop/core-api:dev backend
docker build --target migrate  -t loop/migrate:dev  backend
docker build --build-context backend=backend --target web-client    -t loop/web-client:dev    frontend
docker build --build-context backend=backend --target admin-portal  -t loop/admin-portal:dev  frontend
docker build --build-context backend=backend --target finance-portal -t loop/finance-portal:dev frontend
docker build --build-context backend=backend --target helpdesk-portal -t loop/helpdesk-portal:dev frontend
docker build --build-context backend=backend --target business-portal -t loop/business-portal:dev frontend
```

Behind a TLS-inspecting proxy, add `--secret id=extra_ca,src=<ca-bundle>`
(and `--network host --build-arg HTTPS_PROXY=...` if needed); the
Dockerfiles trust that CA during the build only.

Signed images from CI: `ghcr.io/benjipro-bayou/loop-media/<name>:<commit>`
for core-api, migrate, minio, mc, oauth2-proxy, web-client, admin-portal,
finance-portal, helpdesk-portal and business-portal (private packages; see the security guide to verify).

## 2. Settings

Secrets are never settings: every `*_FILE` setting names a file that the
Vault agent renders.

### core-api

| Variable | Required | Default | Meaning |
| --- | --- | --- | --- |
| `LOOP_HTTP_ADDR` | | `:8080` | Listen address |
| `LOOP_DB_DSN_FILE` | yes | | File holding the PostgreSQL DSN (role `loop_app`) |
| `LOOP_OIDC_ISSUER` | yes | | Token issuer, e.g. `https://<host>/auth/realms/loop` |
| `LOOP_OIDC_AUDIENCE` | | `core-api` | Required token audience |
| `LOOP_OIDC_JWKS_URL` | yes | | Keycloak JWKS URL reachable from core-api |
| `LOOP_S3_ENDPOINT` | yes | | MinIO host:port |
| `LOOP_S3_SECURE` | | `true` | TLS to MinIO |
| `LOOP_S3_REGION` | | `us-east-1` | S3 region name |
| `LOOP_S3_PUBLIC_URL` | | | Base URL clients use for presigned uploads |
| `LOOP_S3_ACCESS_KEY_FILE`, `LOOP_S3_SECRET_KEY_FILE` | yes | | MinIO user `core-api` |
| `LOOP_UPLOAD_BUCKET` | | `quarantine` | Bucket for new uploads |
| `LOOP_UPLOAD_MAX_BYTES` | | `2147483648` | Largest upload (at most 2 GiB) |
| `LOOP_UPLOAD_URL_TTL` | | `15m` | Presigned URL lifetime |
| `LOOP_REDIS_ADDR` | yes | | Redis host:port (TLS) |
| `LOOP_REDIS_USER` | | `core-api` | Redis ACL user |
| `LOOP_REDIS_PASSWORD_FILE` | yes | | Redis password |
| `LOOP_REDIS_CA_FILE` | | | CA for Redis TLS |
| `LOOP_RATE_LIMIT`, `LOOP_RATE_WINDOW` | | `300`, `1m` | Requests per user per window |
| `LOOP_CORS_ORIGINS` | | | Comma-separated allowed origins |
| `LOOP_STEPUP_ACR`, `LOOP_STEPUP_MAX_AGE` | | `mfa`, `5m` | MFA level and age required for payouts |
| `LOOP_SMTP_ADDR` | | | SMTP relay `host:port` for email notices (ADR 0030); STARTTLS required; empty turns email off |
| `LOOP_SMTP_USER`, `LOOP_SMTP_PASSWORD_FILE` | with a login | | Relay login; the password from Vault |
| `LOOP_SMTP_FROM` | with SMTP | | Sender, e.g. `Loop <no-reply@loop.example>` |
| `LOOP_SMTP_CA_FILE` | | | PEM CA for the relay (development); empty uses the system roots |
| `LOOP_FCM_CREDENTIALS_FILE` | | | Firebase service-account JSON for push (ADR 0031); empty turns push off |
| `LOOP_FCM_URL` | | `https://fcm.googleapis.com` | FCM API base (the dev stack points it at dev-fcm) |
| `LOOP_LIVE_INGEST_URL` | | | RTMPS server shown to creators (e.g. `rtmps://live.example:443/app`; TLS ends at the TCP load balancer, which forwards to OME :1935); empty turns LIVE off |
| `LOOP_LIVE_PLAYBACK_URL` | | | Base URL of LL-HLS playback (`<url>/app/<stream id>/llhls.m3u8`) |
| `LOOP_LIVE_WEBHOOK_SECRET_FILE` | with LIVE | | Key OvenMediaEngine signs admission webhooks with (also in its config) |
| `LOOP_LIVE_API_URL`, `LOOP_LIVE_API_TOKEN_FILE` | | | OvenMediaEngine REST API and token, to drop stopped streams |

### Admin, finance and help desk portals (static server)

`LOOP_API_BASE_URL`, `LOOP_OIDC_AUTHORITY`, `LOOP_OIDC_CLIENT_ID`,
`LOOP_CONNECT_SRC` (extra CSP `connect-src` origins), `LOOP_LISTEN`
(default `:8080`), `LOOP_STATIC_ROOT` (default `/srv`). These are public
values; they are served to the browser as `/config.json`.

### Web client

`NEXT_PUBLIC_LOOP_*` values (API base URL, Keycloak authority and client
ID) are built into the client at build time; defaults point at the
development stack (`frontend/apps/web-client/lib/config.ts`). At run time,
`LOOP_UPLOAD_ORIGIN` adds the MinIO origin to the CSP `connect-src`
(default `http://localhost:9000`).

## 3. Kubernetes (RKE2): chart ready, not yet run on a cluster

`infra/k8s/charts/loop` deploys the application workloads (see
`infra/k8s/README.md`):

- core-api (3 replicas, PodDisruptionBudget, spread across nodes), with
  secrets rendered by the Vault agent injector from the paths in
  `values.yaml` (`vault.*`); a pre-install/pre-upgrade Job runs the
  migrations with its own Vault role.
- web client and admin, finance and help desk portals; the portals take their API and
  sign-in URLs at run time, the web client at image build
  (`NEXT_PUBLIC_*` build arguments; open question OQ-I3).
- NGINX ingress per host with TLS, a default-deny NetworkPolicy and only
  the needed flows, Linkerd injection, Prometheus scrape annotations.
- Every pod non-root, read-only root filesystem, no capabilities, seccomp
  RuntimeDefault; service account tokens mounted only where Vault needs
  them.

`bash infra/k8s/validate.sh` (and CI) lints the chart and validates every
object against the Kubernetes 1.33 schemas. It has not been installed on a
cluster yet (task T-011, OQ-F2). The platform services still have to be
installed from their own charts or operators:

- NGINX ingress with TLS in place of the compose gateway (ADR 0001, D-04).
- Linkerd for mTLS between pods.
- Vault HA with TLS and auto-unseal, the agent injector, and one Kubernetes
  auth role per workload (`loop-core-api`, `loop-migrate`).
- PostgreSQL with streaming replication and WAL archiving (see the backup
  guide), Redis with persistence, Keycloak in production mode with its own
  database.
- Object storage: Ceph RGW (ADR 0033; MinIO is for development and test
  only). Create the buckets `quarantine`, `media`, `originals` and
  `restricted`; apply the same rules as `infra/compose/minio/`: a 30-day
  expiry lifecycle on `quarantine` and `restricted`, anonymous GET on
  `media/videos/*`, `media/products/*` and `media/profiles/*` only, and one RGW user each for core-api and
  media-worker with the permissions in `core-api-policy.json` and
  `media-worker-policy.json`. Set `platform.s3Endpoint` and put the keys in
  `vault.s3Path` and `vault.mediaWorkerS3Path`.
- Search: a dedicated 3-node OpenSearch cluster with security on and TLS
  (ADR 0033); user `core-api` with access to the `loop-*` indexes only.
- Images: private GHCR until Harbor runs (ADR 0033, OQ-H3).
- Prometheus with the rules in `infra/observability/prometheus/alerts.yml`
  and Alertmanager routing (ADR 0029): render
  `infra/observability/alertmanager/alertmanager.yml.ctmpl` with
  vault-agent from `secret/loop/alerting`.
- Grafana Tempo in the monitoring namespace for traces (ADR 0028); set
  `platform.otlpEndpoint` (empty turns tracing off) and the sampler.
- Remove development-only pieces: the `loop-dev-cli` password-grant
  client, the dev users, `dev-*.sh`, `seed.sh` and the `dev-seed` image.
- An admission policy that only runs images signed by this repository's CI.

### Replacing the test credentials

The development stack ships test stand-ins for every outside service, so
every path is exercised before the real accounts exist (2026-12-11, more
added 2026-12-18). For a
deployment, swap each one; no code changes:

| Service | Development stand-in | Production |
| --- | --- | --- |
| Email (ADR 0030) | Mailpit with STARTTLS and a random login in `secret/loop/smtp` | Put the company relay's password in `vault.smtpPath` (key `password`); set `platform.smtpAddr`, `smtpUser`, `smtpFrom`, `smtpCIDR`; point `secret/loop/alerting` at the same relay |
| Push (ADR 0031) | `dev-fcm` with a test service account from the dev PKI | Create the Firebase project, download a service-account key, store the JSON in `vault.fcmPath` (key `service_account`); set `platform.push: true`. Optional: without it, open apps still get activity and messages over the event stream (ADR 0032). The mobile build also needs the project's `google-services.json` |
| LIVE ingest (ADR 0020) | `live-tls` on 127.0.0.1:1936 with a dev PKI certificate | TLS ends at the TCP load balancer on `live.<domain>:443` with the real certificate; set `platform.liveIngestURL` to `rtmps://live.<domain>:443/app` |
| SMS sign-up codes (ADR 0052) | Fake sender: codes are logged, and `LOOP_SMS_FAKE_CODE=123456` makes every code `123456` | AfroMessage token in `vault.smsPath`; set `platform.sms.enabled: true` and the sender ID. The fixed code is compose-only and never in the chart |
| Card and mobile-money payments (ADR 0051) | Fake provider with the `dev-pay` checkout page (**Pay (test)** / **Decline**) | Chapa keys in `vault.chapaPath`; set `platform.chapa` |
| Google Play coin packs (ADR 0051) | None: without `LOOP_PLAY_PACKAGE` the server offers no Play products and the Android app buys through the checkout page instead | Service account in `vault.playPath`; set `platform.playPackage` |
| Visual classifier (ADR 0057) | `dev-classifier`: no model, scores marker colours (magenta holds, orange reviews) | Set `mediaWorker.classifierURL` to the on-prem model service |
| Child-safety hash list (ADR 0054) | One test entry, the MD5 of `infra/compose/testdata/hash-match-test.mp4` | Hotline list in `vault.mediaWorkerHashListPath`; set `mediaWorker.hashList: true` |

Roll core-api after changing Vault values (it reads them at start).

### Before a public launch

These are decided (ADR 0033) but need people or agreements outside the
code:

- **Child sexual abuse and terrorist content (blocker).** Apply for
  Microsoft PhotoDNA Cloud, set up mandatory reporting with NCMEC or the
  national hotline, and join GIFCT later. Legal owns the agreements. Until
  hash matching runs, do not open sign-up to the public.
- **Licences.** OvenMediaEngine (AGPL) and FFmpeg with libx264 (GPL) are
  used unmodified and on-prem; legal confirms, and the decision is
  revisited if images are ever shipped to third parties.
- **Restricted ad categories.** Legal confirms the per-country list for
  alcohol, financial services and health (ADR 0019, "Billing and
  categories").
- **Owners.** Fill in the names in the close report, section 7.

## 4. Test APK and sample data

- Test APK of the mobile app: built by `.github/workflows/android.yml`;
  see [manuals/testers.md](manuals/testers.md).
- Sample data for demos and testing: `bash infra/compose/seed.sh` (4
  creators, 12 videos, comments, earnings, payouts, connectors). Development
  only.

Until the chart has run on a cluster, the Compose stack is for development and single-host trials
only, not production.
