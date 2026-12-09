# Threat model (first release, as built on 8 December 2026)

Method: STRIDE over the parts that exist today (see
[docs/architecture.md](../../docs/architecture.md)). Each threat names the
control in place and the evidence, or says it is open. Review it whenever a
module, an external connection or a trust boundary is added.

## Assets

Creator and viewer accounts; staff accounts with finance and admin rights;
money owed to creators (the ledger); video files and comments; secrets in
Vault; the audit log.

## Trust boundaries

1. Internet to gateway (and to MinIO for presigned uploads).
2. Gateway to core-api, Keycloak and oauth2-proxy.
3. core-api to PostgreSQL, Redis, MinIO.
4. Vault to every service (secret files).
5. CI to the image registry.

## Threats and controls

| # | STRIDE | Threat | Control today | Evidence | Gap |
| --- | --- | --- | --- | --- | --- |
| 1 | Spoofing | Forged or expired token | JWT checked against Keycloak JWKS: signature, issuer, audience, expiry | `TestJWTVerifier`, `TestMiddlewareRejectsMissingAndBadTokens` | |
| 2 | Spoofing | Stolen refresh token reused | Refresh tokens rotate; a used one is rejected | Smoke test step 1b | No device binding |
| 3 | Spoofing | Staff account takeover by password alone | Staff portals and docs require OTP (`acr=mfa`); money actions need OTP within 5 minutes | `TestPayoutMakerChecker`, portal e2e | Help desk and business portals not built |
| 4 | Tampering | SQL injection | sqlc-generated, parameterised queries only | Code review; gosec G201/G202 clean | |
| 5 | Tampering | Ledger edited after the fact | Triggers reject UPDATE and DELETE; entries must balance | `TestLedgerRejectsUnbalancedAndChangedRows` | |
| 6 | Tampering | Audit log edited or truncated | Append-only triggers, `loop_app` may only SELECT and INSERT, hash chain verified in Go | `audit_test.go`, `core-api audit-verify` | Chain head not anchored outside the database (OQ-H1) |
| 7 | Tampering | Malicious upload (malware, wrong type, oversize) | Type allowlist, size limit, stored size checked on completion; uploads land in `quarantine` | `TestUploadFlow`, `TestUploadAboveEnvironmentLimitIs422` | No malware scan yet (ClamAV); no transcoding |
| 8 | Tampering | Supply chain: tampered image | Base images pinned by digest; Trivy gate; cosign keyless signing and SBOM on main | security workflow | No admission policy verifying signatures yet (needs RKE2) |
| 9 | Repudiation | Staff deny a payout or connector change | Actor recorded in the audit log in the same transaction | `TestAuditRecordsPrivilegedActions` | Sign-in events stay in Keycloak only |
| 10 | Information disclosure | Secrets in code, images or environment | Vault-rendered files per service; smoke test scans container configs | Smoke test step 7 | Dev Vault uses one unseal key on a volume (dev only) |
| 11 | Information disclosure | Errors leak internals | problem+json with generic detail for 500s | `TestWriteProblemRendersProblemAndHidesInternalErrors` | |
| 12 | Information disclosure | API docs exposed | Docs behind oauth2-proxy with OTP, and core-api checks staff role | `TestDocsAreStaffOnly` | |
| 13 | Information disclosure | Cross-site reads, clickjacking, XSS in portals | Security headers on every response; CSP `script-src 'self'` (portals) or nonce (web); `frame-ancestors 'none'`; CORS allowlist | `TestSecurityHeaders*`, `TestCORSAllowsOnlyListedOrigins`, portal e2e | |
| 14 | Information disclosure | Connector secrets stored in plain text | Settings rejecting secret-looking keys; secrets only as `vault:` references | `TestConnectorsAdminOnlyAndSecretsAsVaultRefs`, `TestValidateVersion` | |
| 15 | Denial of service | Request floods | 300 requests a minute per user in Redis; body and page size limits; statement timeout 5 s | `TestRateLimitHeadersAnd429` | Per-IP limit (20 req/s) only at the development gateway; k6 test checks the per-user limit under a burst; no capacity test yet |
| 16 | Elevation of privilege | Calling staff operations without the role | Roles checked in the service layer, not only HTTP | `TestStaffOperationsRejectUsersWithoutTheRole`, `TestServicesAuthorizeWithoutTheHTTPLayer` | ABAC policy set (OPA) not written |
| 17 | Elevation of privilege | One finance user moves money alone | Maker-checker: approver must differ from requester | `TestPayoutMakerChecker` | |
| 18 | Elevation of privilege | Compromised app reads another module's data or changes schema | `loop_app` has no DDL; module boundaries tested | `boundaries_test.go` | All modules share one database role today |

## Not yet assessed

Media processing, live streaming, messaging, the outbox relay and
consumers, bank connectors and webhooks, Kubernetes and Linkerd, the help
desk and business portals. Each needs its rows here before it ships.

## Penetration test

The third-party test is in phase 6 (hardening). Risk R-04 asks for SAST
and DAST every sprint: gosec, Trivy, Schemathesis and an OWASP ZAP API scan
of the running stack run on every pull request. See the
[security assessment](../../docs/reports/security-assessment-2026-12-08.md).
