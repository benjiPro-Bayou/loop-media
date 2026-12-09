# Security assessment, 8 December 2026

Audience: the security engineer and the product owner. What was tested in
the Gate I review, what was found, and how each finding was handled. This
is an internal assessment with automated tools plus a code review; it is
not a substitute for the third-party penetration test planned before
production.

## Scope and method

- Target: the development stack (Compose) at the PR 9 commit, core-api
  through the gateway, the web client, the admin and finance portals and
  the mobile app's web build.
- DAST: OWASP ZAP 2.17.0 API scan, driven by the OpenAPI 3.1 contract,
  with a signed-in creator's token on every request
  (`security/scan/zap-api-scan.sh`, rule levels in
  `security/scan/zap-rules.tsv`).
- SAST: gosec 2.30.0 over the Go code (0 findings).
- Load and abuse: k6 (`backend/test/load/feed.js`), including a burst past
  the per-user rate limit.
- Accessibility: axe-core 4.14, WCAG 2.0 to 2.2 A and AA.
- Code review of authorisation, input validation, SQL, secrets handling
  and the new code in this PR (seed tool, telemetry, Helm chart, mobile
  server setting).

## Results

| Check | Result |
| --- | --- |
| ZAP API scan | 0 failures, 113 rules passed, 1 warning (false positive, below) |
| gosec | 0 findings |
| Rate limit under burst | 400 requests from one user: only 200 and 429 responses, no 5xx |
| Read latency at 15 req/s | p95 3.4 ms, 0% errors |
| axe | 0 serious or critical after fixes |
| Secrets in repository | none found (pattern search over tracked files) |

## Findings

| ID | Finding | Severity | Status |
| --- | --- | --- | --- |
| SA-01 | ZAP rule 40018 (SQL injection, boolean based) on `POST /v1/admin/connectors/{connector_id}/versions`, parameter `base_url`. ZAP saw different responses for `' AND '1'='1` and `' OR '1'='1`. Reproduced by hand: the request fails request validation (400, invalid `connector_id`) before any query runs, and the response differs only in the echoed validation message. All queries are sqlc-generated with parameters. Earlier runs flagged `cursor` and `payee_id` the same way; both also fail validation first. | None (false positive) | Closed; rule kept as a warning so new hits are triaged |
| SA-02 | Request validation runs before the role check, so a signed-in user without the admin role gets 400 (not 403) for a malformed admin request. It reveals only what the published OpenAPI file already shows. | Low | Accepted; documented |
| SA-03 | Validation messages include parser details (for example "invalid UUID length: 53"). No internals, paths or stack traces. | Informational | Accepted |
| SA-04 | Errors are `application/problem+json`, which ZAP reports as an unexpected content type (rule 100001). | Informational | Rule set to INFO |
| SA-05 | Third-party images had critical findings (test report). Keycloak, OpenSearch and the gateway's nginx were moved to their latest releases in this PR; Vault stays on 1.21 until the 2.x upgrade is planned (OQ-I5). | Medium | Partly fixed; CI's Trivy report shows the remainder |
| SA-06 | The test APK may use plain HTTP and is signed with a development key. It is built only by CI, named "Loop (test)", and the tester guide says never to publish it. Release builds must not set `LOOP_TEST_BUILD`. | Low | Accepted for testing |
| SA-07 | Five accessibility issues (contrast in portal sidebars and status pills, a link whose name did not include its visible text, mobile tab roles, placeholder contrast). | Medium (WCAG AA) | Fixed |

## Not tested

Media files (ClamAV and transcoding are not built), live streaming, bank
connectors, the outbox relay, a real Kubernetes cluster (NetworkPolicies,
Linkerd mTLS and Vault injection are validated statically only), and
manual exploratory testing of business logic.
