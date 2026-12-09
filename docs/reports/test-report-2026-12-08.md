# Test report, 8 December 2026

Audience: QA and management. Results of a fresh run of every suite on main
at 64898a1 (after PR 6), in the build sandbox, plus the CI security scans of
PR 6. Re-run any of them with the commands given.

## Summary

| Suite | Tool | Result | Command |
| --- | --- | --- | --- |
| Backend unit and architecture | go test | **23 passed**, 0 failed | `cd backend && make test-unit` |
| Backend integration | go test + testcontainers (PostgreSQL 16, Redis 7) | **26 passed**, 0 failed, 1 skipped (the contract test, run separately below) | `make test-integration` |
| API contract | Schemathesis 4.35.2, all checks, all phases | **12 of 12 operations, 1,221 generated cases passed**, 0 failures; JUnit 13 cases, 0 failures | `make test-contract` |
| OpenAPI lint | Spectral with house rules | Passed (CI, backend workflow) | `make lint` |
| Frontend unit | Vitest | **9 passed** (api-client 4, finance money 3, admin connector form 2) | `npm test -w <package>` |
| End-to-end, web | Playwright against the running stack | **2 passed** | `npx playwright test -c apps/web-client/playwright.config.ts` |
| End-to-end, admin portal | Playwright | **3 passed** | `... -c apps/admin-portal/...` |
| End-to-end, finance portal | Playwright | **1 passed** | `... -c apps/finance-portal/...` |
| End-to-end, mobile (Expo web build) | Playwright | **1 passed**, 1 skipped (screenshot capture, runs only when `LOOP_SHOTS_DIR` is set) | `... -c apps/mobile-client/...` |
| Stack smoke test | bash, curl, jq | **Passed**, 10 steps (1, 1b, 2 to 9) | `bash infra/compose/smoke-test.sh` |
| Static analysis (Go) | gosec 2.30.0 | **0 issues** in 31 files, 3,337 lines; 2 `#nosec` with written reasons | security workflow |
| Go dependency vulnerabilities | govulncheck | Passed (CI, backend workflow) | backend workflow |
| Image scan, images built here | Trivy 0.77.0, HIGH and CRITICAL with a fix | **0 findings** in all 8 images | security workflow |
| Restore drill | backup.sh, restore.sh | **Passed**, RTO 85 s | [restore-drill-2026-12-08.md](restore-drill-2026-12-08.md) |
| Load test | k6 1.4.2, read path, 15 req/s for 60 s over 5 users | **Passed**: p95 3.4 ms, 0% errors; burst of 400 past the limit got only 200/429 | `bash infra/compose/load-test.sh` |
| DAST | OWASP ZAP 2.17.0 API scan from the OpenAPI contract, signed in | **0 failures**, 113 rules passed, 1 warning triaged as a false positive | `bash security/scan/zap-api-scan.sh` |
| Penetration test (manual, third party) | | **Not run**; still needed before production | |
| Accessibility | axe-core 4.14 (WCAG 2.0 to 2.2 A and AA) at phone, tablet and desktop widths | **0 serious or critical** after 5 fixes | the `responsive.spec.ts` end-to-end tests |
| Layout at phone, tablet and desktop widths | Playwright | **Passed** in all four apps (no sideways scrolling) | the `responsive.spec.ts` end-to-end tests |
| Alert rules | promtool | **Passed** | `bash infra/observability/test-alerts.sh` |
| Helm chart | helm lint, kubeconform (Kubernetes 1.33) | **28 of 28 objects valid** | `bash infra/k8s/validate.sh` |
| Vault and Keycloak restore drill | backup-secrets.sh, restore-secrets.sh | **Passed**, RTO 93 s, secrets and realm keys unchanged | `bash infra/compose/secrets-drill.sh` |

## Backend tests by area

**Unit (23).** Problem responses hide internals; request ID; JSON body
rules; cursors; page sizes and `RowLimit`; JSON normalisation; security
headers and stripped server headers; CORS never `*`; rate-limit middleware;
JWT verification (signature, issuer, audience, expiry); role and step-up
checks; connector version validation (secrets only as Vault references);
audit canonical form, hash chaining and chain checks; the portals' static
server (files, app shell, config, headers, methods, bad config); module
boundaries (no cross-module store imports; queries and migrations stay in
their own schema).

**Integration (26).** Health endpoints public; authentication on every
`/v1` route; user created on first call; upload flow (type, size,
completion size check); upload above the configured limit; feed cursor
pagination; comments; non-JSON bodies rejected; undeclared methods 405 with
`Allow`; JSON normalisation; payout maker-checker with step-up, idempotent
retry and balance check; ledger rejects unbalanced and changed rows; audit
(actions recorded with the actor, commits with the business write,
append-only, tampering detected, concurrent writers); connectors admin-only
with Vault references; docs staff-only and served; security headers on
every operation; every staff operation rejects users without the role;
services authorise without the HTTP layer; rate-limit headers and 429; CORS
allowlist.

**Contract.** Schemathesis ran examples, coverage, fuzzing and stateful
phases. Two warnings, not failures: three operations mostly returned 404
for generated IDs (no matching data), and six mostly rejected generated
data (validation working as designed).

## Third-party images (reported, not gating)

Trivy, HIGH and CRITICAL with a fix available, from the PR 6 CI run. These
come from upstream images; a fix means a newer upstream release.

| Image | OS packages | Bundled binaries or libraries |
| --- | --- | --- |
| hashicorp/vault 1.21 | 32 (2 critical) | vault binary 57 (3 critical) |
| keycloak/keycloak 26.4 | 26 (2 critical) | Java libraries 73 (7 critical) |
| opensearchproject/opensearch 3.3.2 | 288 | Java libraries 233 (11 critical) |
| nginxinc/nginx-unprivileged 1.29 (gateway) | 71 (1 critical) | |
| nats 2.12 | 12 | nats-server 11 |
| redis 7 | 7 | |
| postgres 16 | 0 | gosu 26 (1 critical) |

Action: move each to its latest patched tag and re-pin digests; replace the
compose gateway's nginx image (as was done for the portals) or rebuild it.
These counts are why risk R-04 stays open.

## Not covered yet

Load and soak tests against the SLO targets; DAST and penetration test;
accessibility (keyboard and WCAG 2.2 AA); media scanning and transcoding,
live, outbox relay and consumers, bank connectors (not built).

## Added in the Gate I review

The rows above for load, DAST, accessibility, layout, alert rules, the
Helm chart and the Vault and Keycloak drill were added on 8 December 2026
by the Gate I review ([gate-i-review.md](gate-i-review.md)); details and
triage are in the
[security assessment](security-assessment-2026-12-08.md).
