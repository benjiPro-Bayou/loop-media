# ADR 0006: Development stack in Docker Compose, secrets from Vault

- Status: Accepted (Gate F, 8 December 2026; merged in PR 4 at the product owner's request)

## Context

Gate F: containerise every service and start everything with one
`docker compose` command. The brief requires multi-stage, distroless,
non-root images with a read-only root filesystem, and no secrets in code,
images or environment files: Vault only. Production runs on RKE2.

## Decision

**One command.** `docker compose -f compose.dev.yml up -d --build --wait`
starts 15 containers, 11 long-running and 4 one-shot jobs, in dependency
order: Vault, Vault bootstrap, Vault agent, PostgreSQL, migrate, Redis,
NATS JetStream, MinIO and its setup job, OpenSearch, Keycloak and its setup
job, core-api, oauth2-proxy and an NGINX gateway. Only the gateway (8080)
and MinIO (9000, for presigned uploads) listen on the host, on 127.0.0.1.
Gate G adds the web client and the admin and finance portals on 3000 to
3002 ([ADR 0007](0007-frontends.md)).

**Images built here.** `backend/Dockerfile` builds core-api and migrate:
the Go build runs in a pinned `golang` image, and the runtime image is
`distroless/static` as user 65532, with a health probe built into the binary
(`core-api healthcheck`). MinIO, mc and oauth2-proxy are compiled from pinned
module versions by `infra/images/Dockerfile.go-binary`. MinIO no longer
publishes community images, and Quay was not reachable from the build
environment. Every image we run can therefore be built, scanned and signed
in our own pipeline and pushed to Harbor. Upstream images are pinned by
digest.

**Secrets.** On first start, `vault-bootstrap` initialises Vault, generates
every password and key at random into KV, creates an internal CA (PKI),
and gives the Vault agent an AppRole login. The agent renders each
service's files into one volume, a folder per service. Each service mounts
only its own folder, read-only, and reads `*_FILE` paths. Redis runs TLS
only, with a certificate from the Vault CA. PostgreSQL has two roles:
`loop_migrator` owns the schemas and runs migrations, and `loop_app` (core-api)
can only read and write data. MinIO gives core-api a user limited to the
upload bucket. Keycloak accepts its bootstrap admin password only in an
environment variable, so a wrapper reads the file at start and exports
the value to that one process.
The smoke test checks that no secret value appears in any container's
configuration.

**Sign-in.** Keycloak imports realm `loop`: roles `staff`, `admin` and
`finance`; client `docs-proxy` for the docs; and `loop-dev-cli` (password
grant, development only) for scripts and the smoke test. Every access token
carries audience `core-api`. A browser flow implements step-up: password is
level 1 (`acr` = `password`), and OTP is level 2 (`acr` = `mfa`), matching
core-api's step-up and docs policy. The gateway sends `/docs` and
`/openapi` through oauth2-proxy, which asks for `acr=mfa` and forwards the
access token. core-api still checks the staff role and MFA itself (ADR 0005).

**Hardening.** Every container has `no-new-privileges` and drops all
capabilities. PostgreSQL adds back the five it needs to switch to its own
user. Every container except Keycloak, OpenSearch and NATS has a read-only
root filesystem; those three write inside their image. Everything built
here runs as non-root.

## Development-only shortcuts (not for production)

- Vault: one unseal key on a volume, HTTP on the private network, one agent
  for all services. Production: HA Vault with TLS and auto-unseal, and the
  agent injector with one policy per workload on RKE2.
- PostgreSQL and MinIO without TLS on the private network, and Keycloak in
  `start-dev` mode with its embedded database. oauth2-proxy cookies are not
  `Secure`, because the stack runs on plain HTTP on localhost.
- OpenSearch runs with its security plugin off (no TLS, no users) on the
  private network, reached only by core-api; it holds only rebuildable
  search indexes (ADR 0014). Production: TLS and a `core-api` user from
  Vault (`LOOP_SEARCH_USER`, `LOOP_SEARCH_PASSWORD_FILE`,
  `LOOP_SEARCH_CA_FILE`). NATS is used by the
  outbox relay and the notifications consumer (ADR 0013), over TLS with a
  certificate from Vault's internal CA.

## Open questions (for the tracker, with OQ-01 onwards)

- OQ-F1: MinIO community edition is in maintenance mode, and its last
  source release is February 2026. Keep MinIO (the brief names it) built
  from source, buy MinIO's commercial edition, or move to another
  S3-compatible store? The code only uses the S3 API.
- OQ-F2: RKE2 manifests and Helm charts are not part of Gate F as worded.
  The default plan is to add them with the deployment sprint.
