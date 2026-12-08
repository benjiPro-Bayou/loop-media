# ADR 0008: Token rotation, CI security gates and the audit log

- Status: Accepted (Gate H security sprint, 8 December 2026; merged in PR 6 at the product owner's request)
- Tracker: T-010 (CI gosec, Trivy, signing), T-012 (token rotation),
  T-013 (audit log)

## Context

After the first Gate H tracker update, three checklist items were still
open: CI security scans and image signing, short-lived access tokens with
refresh-token rotation, and an append-only audit log. Sol chose to close
these before Gate I.

## Decision

**Tokens (T-012).** Realm `loop` issues access tokens that live 10 minutes
(`accessTokenLifespan` 600). Refresh tokens rotate on every use and a used
refresh token is rejected (`revokeRefreshToken` true,
`refreshTokenMaxReuse` 0). The realm file and the Keycloak setup job both
set this, so an existing development volume picks it up. The smoke test
checks the lifetime, that a refresh returns a new refresh token, and that
replaying the old one fails with 400.

**Static analysis (T-010).** gosec v2.30.0 runs on every pull request and
fails on any finding. Findings were fixed rather than excluded: page sizes
are clamped before the `int32` conversion (`httpx.RowLimit`), and the health
probe builds its URL from a validated port on 127.0.0.1. Two remaining
reports are justified in place with `#nosec` and a reason (an operator
configured secret path; a response replayed from our own idempotency store).
govulncheck stays in the backend workflow.

**Image scanning (T-010).** Trivy 0.77.0 (pinned by digest) scans every
image built here and fails the build on a HIGH or CRITICAL finding that has
a fix. Third-party images (PostgreSQL, Keycloak, Vault, Redis, NATS,
OpenSearch, NGINX) are scanned and reported without failing the build,
because a fix there means a new upstream release. To get our images clean:

- base images are pinned by digest to current releases, and the Alpine tool
  stage runs `apk upgrade` (`APK_UPGRADE`, default true);
- MinIO, mc and oauth2-proxy are rebuilt with patched Go dependencies through
  an `UPGRADE` build argument (`go get` of the fixed module versions), listed
  in `compose.dev.yml`;
- the admin and finance portals no longer use nginx-unprivileged, which
  carried unfixed OS findings. A 28 MB distroless image runs
  `backend/cmd/static-server`, a standard-library Go server that serves the
  built files and `/config.json`, sets the CSP and security headers, allows
  only GET and HEAD, and runs as user 65532 on a read-only root filesystem.
  Building the portals now needs the backend as a second build context:
  `docker build --build-context backend=backend --target admin-portal frontend`
  (compose does this for you).

**Signing (T-010).** On every merge to main, after the scans pass, CI pushes
each built image to GitHub Container Registry as
`ghcr.io/<owner>/loop-media/<name>:<commit>`, signs it with cosign
(keyless, GitHub OIDC) and attaches a CycloneDX SBOM attestation. Harbor
replaces GHCR when the on-premises pipeline exists (ADR 0001, Q8); the
steps stay the same.

**Audit log (T-013).** A new `audit` schema holds `audit.events`, written
by `internal/audit.Record` inside the caller's transaction, so an audit row
commits or rolls back with the action it describes. Recorded today: payout
requested and approved, connector created, connector version created. Each
row holds the actor, action, subject and a small `details` object (IDs and
amounts, never secrets; connector secret references are Vault paths).

- The database assigns `seq`, `occurred_at`, `prev_hash` and `hash` in a
  BEFORE INSERT trigger, under a transaction-scoped advisory lock, so the
  chain follows commit order and has no gaps, and a client cannot choose
  these values.
- `hash = sha256(prev_hash || canonical(row))`, where the canonical form is
  a length-prefixed encoding of the fields with the time in UTC. The first
  row chains from 32 zero bytes.
- Triggers reject UPDATE, DELETE and TRUNCATE, and `loop_app` holds only
  SELECT and INSERT on the table.
- `audit.Verify` re-computes every hash in Go (not with the database's own
  function) and reports the first broken row. `core-api audit-verify` runs
  it and exits 1 on a broken chain; the smoke test runs it.

Audited writes are serialised by the lock. That is fine for staff actions;
high-volume events do not belong in this log.

## Tests

Unit tests for the canonical encoding and the chain checks, and for
`RowLimit` and the static server. Integration tests (testcontainers): the
four actions are recorded with the right actor; a rejected payout and a
rolled-back transaction leave no row; UPDATE, DELETE and TRUNCATE fail and
forged chain fields are overwritten; changed details, a deleted row and a
changed actor are detected; 8 concurrent writers produce one gap-free chain.
The smoke test checks token rotation, the audit chain and `loop_app`'s
grants.

## Open questions

- OQ-H1: a hash chain shows tampering only if the head hash is kept
  somewhere the database administrator cannot change. Where should the head
  be anchored (for example a WORM bucket, the SIEM, or a signed daily
  export), and how long are audit rows kept?
- OQ-H2: which further actions must be audited (sign-in events stay in
  Keycloak; moderation, role changes and help desk actions arrive with their
  modules)? Default: every staff write is audited as its module is built.
- OQ-H3: GHCR packages created by CI are private to the repository owner.
  Confirm GHCR is acceptable until Harbor exists.
