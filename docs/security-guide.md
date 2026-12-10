# Security guide

Audience: security and operations. What protects Loop today, how to rotate
keys, and what is still open. The threat model is in
[security/threat-model](../security/threat-model/README.md).

## Header standard

Every response from core-api carries the headers in the project pack
(section 4): `Strict-Transport-Security`, `Content-Security-Policy:
default-src 'none'; frame-ancestors 'none'`, `X-Content-Type-Options:
nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`,
`Permissions-Policy`, `Cross-Origin-Resource-Policy: same-origin`,
`Cache-Control: no-store` and `X-Request-ID`; `Server` and `X-Powered-By`
are removed. Rate-limit headers are on every response and `Retry-After` on
429. Tests: `TestEveryOperationRequiresAuthenticationAndSendsSecurityHeaders`,
`TestSecurityHeadersOnSuccessAndNonAPIResponses`.

The web client sends a per-request nonce CSP. The admin and finance portals
are served by `backend/cmd/static-server` with `script-src 'self'`,
`frame-ancestors 'none'` and `connect-src` limited to the API and Keycloak.
The smoke test checks all three.

CORS: an allowlist of portal origins (`LOOP_CORS_ORIGINS`), never `*`.

## Authentication and authorisation flows

| Who | Flow | Token | Extra checks |
| --- | --- | --- | --- |
| Creators and viewers (web) | Authorization code with PKCE, Keycloak realm `loop` | Access 10 minutes, refresh rotates on every use | |
| Mobile app | Same, through expo-auth-session; refresh token in the device's secure store | Same | |
| Admin portal | Same, with `acr_values=mfa` (OTP) | Same | Role `admin` checked by core-api on every call |
| Finance portal | Same, with `acr_values=mfa` | Same | Role `finance`; payouts need OTP within the last 5 minutes (`LOOP_STEPUP_MAX_AGE`); approver differs from requester |
| API docs (`/docs`, `/openapi`) | oauth2-proxy at the gateway, `acr=mfa` | Session cookie, then Bearer to core-api | Role `staff` and MFA checked again by core-api |
| Scripts, smoke test | Password grant on client `loop-dev-cli` | | Development only. Must not exist in production |

Authorisation lives in the service layer (each module's `Service` calls
`authz.RequireRole` and the step-up policy), so it holds even if a module is
called without HTTP. Role-based checks are tested for every operation.
Attribute-based rules (ABAC, OPA in `security/opa/`) are not written yet.

## Secrets

- Vault is the only store. In the development stack `vault-bootstrap`
  generates every secret once (random, never printed) under
  `secret/loop/<service>`, and the Vault agent renders them to files in the
  `secrets` volume. Each container mounts only its own folder, read-only.
- No secret is in code, an image, an environment variable or an
  environment file. Keycloak's bootstrap admin password is only accepted
  as an environment variable; a wrapper reads the file and exports it to
  that one process.
- Uploads are scanned with ClamAV before anything decodes them; infected
  or unreadable files go to a restricted bucket. FFmpeg may open only
  known video containers from local files (ADR 0015).
- Search queries are sent to OpenSearch as structured JSON, never as a
  query string, and results are re-checked through the owning module.
- Redis uses TLS with a certificate from Vault's PKI engine (`pki/`, role
  `internal`, 30-day maximum).
- Connector secrets are stored as `vault:` references, never values.

## Key and secret rotation

| What | How today (development stack) | Production target |
| --- | --- | --- |
| Keycloak signing keys | Keycloak admin console or `kcadm.sh`: add a new RSA key provider with higher priority, wait for the longest token lifetime (10 minutes), then disable the old key. core-api picks up keys from JWKS automatically. | Same, scheduled every 90 days |
| Service passwords (PostgreSQL roles, Redis, MinIO, OpenSearch in production) | Write a new value at `secret/loop/<service>` in Vault, then apply it to the data store (for example `ALTER ROLE loop_app PASSWORD ...`), and restart the service that reads it so it reads the new file. The development bootstrap only writes missing values, so it will not undo a rotation. | Vault database secrets engine with short leases, so rotation is automatic |
| Redis TLS certificate | Issued by Vault PKI with a 30-day maximum; restart Redis and core-api after the agent renders a new one | Agent templates re-render before expiry |
| core-api staff directory client (`core-api-directory`, ADR 0026) | New value at `secret/loop/keycloak-directory`, run `keycloak-init` (sets it on the client), restart core-api | Same, through the Vault injector (`vault.directoryPath`) |
| oauth2-proxy cookie secret | New value at `secret/loop/oauth2-proxy`, restart oauth2-proxy (signs everyone out of the docs) | Same |
| Vault unseal key and root token | Development: one key on the `vault-init` volume. | HA Vault with auto-unseal; root token revoked after setup |
| Image signing | Keyless (GitHub OIDC through Sigstore); nothing to rotate | Same, or a KMS key when moving to Harbor |

Rotation of the development stack's secrets is not automated or tested
yet; the steps above are the manual procedure.

## Data protection in the database

- `loop_migrator` owns the schemas and runs migrations; `loop_app` (core-api)
  has data access only, no DDL.
- The ledger (`payments.journal_entries`, `payments.postings`) is
  append-only and every entry must balance.
- The audit log (`audit.events`) is append-only and hash-chained. Run
  `docker compose -f compose.dev.yml exec core-api /core-api audit-verify`
  to check it; it exits 1 and names the first broken row if the chain was
  changed.

## Containers and supply chain

- Images built here are multi-stage, distroless (`gcr.io/distroless/static`
  or `nodejs24`), run as user 65532, with a read-only root filesystem,
  `no-new-privileges` and all capabilities dropped.
- CI on every pull request: gosec (fails on any finding), govulncheck,
  Trivy (fails on fixable HIGH or CRITICAL in our images; third-party images
  reported), Spectral, Schemathesis.
- On main: images are pushed to GHCR, signed with cosign (keyless) and get
  a CycloneDX SBOM attestation (ADR 0008). First signed run: 8 December 2026, after the digest fix in PR 7.
- Verify a signature:
  `cosign verify ghcr.io/benjipro-bayou/loop-media/core-api:<sha> --certificate-identity-regexp 'https://github.com/benjiPro-Bayou/loop-media/' --certificate-oidc-issuer https://token.actions.githubusercontent.com`

## Pen-test report

No third-party penetration test yet; it is in phase 6 of the plan. Before
go-live: an external test of the gateway, the portals and the API, with
zero open high or critical findings as the exit criterion.

Meanwhile an OWASP ZAP API scan, signed in and driven by the OpenAPI
contract, runs in CI on every pull request (`security/scan/zap-api-scan.sh`).
Findings and their triage: [security assessment, 8 December 2026](reports/security-assessment-2026-12-08.md).

## Open items

- ABAC policy set (checklist item "RBAC and ABAC policies tested").
- Anchor the audit chain head outside the database; retention (OQ-H1).
- TLS everywhere, Linkerd mTLS, Vault HA, admission control that verifies
  image signatures: all part of the RKE2 work (T-011).
- Service accounts in Keycloak for service-to-service calls (T-003).
