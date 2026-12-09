# Project close report: build engagement, Gates A to I

Audience: management. Date: 8 December 2026. Covers the engagement that
took Loop from an empty repository to a running first slice, in nine
approval gates. It is the handover point, not the end of the product
build: most of the platform in the plan is still to be built, and this
report says exactly what is and is not done.

## 1. Outcome in one paragraph

The foundation, the API and security core, and the first frontends are
built, tested and merged: a Go modular monolith with an OpenAPI 3.1
contract, Keycloak sign-in with MFA for staff, a double-entry ledger with
maker-checker payouts, an append-only hash-chained audit log, secrets only
from Vault, hardened distroless containers, and web, mobile, admin and
finance apps, all started by one Docker Compose command. CI runs unit,
integration, contract, end-to-end and security tests on every change.
Media processing, live streaming, events delivery, bank connectors,
Kubernetes and observability are not built. **12 of the 30 checklist items
are ticked.**

## 2. Gates

| Gate | What was delivered | Approved |
| --- | --- | --- |
| A | Checklist and folder review; 9 scope decisions (ADR 0001) | 8 Dec 2026 |
| B | Implementation plan: 14 sprints, 27 weeks | 8 Dec 2026 |
| C | OpenAPI-first API, server, tests (PR 1) | Merged |
| D | Security headers, auth, rate limits, CORS, tests (PR 2) | Merged |
| E | Swagger UI for staff with MFA, Spectral house rules, Schemathesis (PR 3) | Merged |
| F | Every service containerised; one-command Compose stack with Vault (PR 4) | Merged |
| G | Web, mobile, admin and finance apps on the generated client (PR 5) | Merged |
| H | Tracker updates; security sprint: token rotation, CI scans and signing, audit log (PR 6, fix PR 7) | Merged |
| I | This handover set (see section 5) | Awaiting review |

## 3. Status against the checklist (project pack section 1)

| Area | Ticked | Open |
| --- | --- | --- |
| Foundation | Monorepo; Compose stack; CI with security gates and signed images | RKE2 with Linkerd |
| Identity and security | 10-minute tokens with rotation; security headers; audit log | Keycloak service accounts; MFA on help desk and business portals (not built); ABAC policies |
| Core API | All 5: OpenAPI source of truth; Swagger with examples and errors; Idempotency-Key; cursor pagination; problem+json | |
| Media pipeline | Presigned upload with size and type enforced | ClamAV; FFmpeg to HLS; live over RTMPS or SRT |
| Events and integrations | | Outbox relay test; idempotent consumers; bank connector sandbox; dead-letter queue |
| Frontend | | Help desk and business portals; remaining screens; WCAG 2.2 AA |
| Operations | | Kubernetes probes; tracing; restore drill with agreed RPO and RTO (a first drill passed: section 6); load test |

Each ticked item has a "Passed" line in the pack naming its test. Each
open item needs an owner and a date to meet the handover acceptance rule;
section 7 proposes them for the product owner to confirm.

## 4. Milestones

| Milestone | Status |
| --- | --- |
| M1 Architecture signed off | Done |
| M2 Foundation deployed | In progress: local stack and CI security gates done; RKE2 open |
| M3 Core API with security headers | In progress: headers, auth, contract tests, token rotation, audit log done; ABAC open |
| M4 Media upload to playback | In progress: presigned upload only |
| M5 Clients in beta | In progress: four of six apps, for the current API |
| M6 Sandbox payout passes | In progress: ledger and maker-checker done; bank sandbox open |
| M7 Handover accepted | This gate |

## 5. Handover documents

| Document | Where |
| --- | --- |
| Architecture decision records | `docs/adr/` (8 records and an index mapping the decisions log) |
| System architecture and data flow | `docs/architecture.md` |
| API reference | `docs/api/README.md`; Swagger UI at `/docs/`; spec at `/openapi/v1.json` |
| Security guide | `docs/security-guide.md`; threat model in `security/threat-model/` |
| Deployment guide | `docs/deployment-guide.md` |
| Runbooks | `docs/runbooks/` (6) |
| Backup and disaster recovery | `docs/backup-and-restore.md`; scripts in `infra/compose/` |
| User and admin manuals | `docs/manuals/` |
| Test reports | `docs/reports/test-report-2026-12-08.md`, `docs/reports/restore-drill-2026-12-08.md` |
| Project close report | This file |

Gaps inside them, stated in each document: no Helm charts (deployment), no
alerts (runbooks are keyed to today's signals), no pen-test report
(security), no load test (test report), no moderator or help desk manual
(portals not built).

## 6. Evidence highlights

- 23 unit, 26 integration, 1,221 contract cases, 7 end-to-end tests and the
  10-step smoke test pass (test report).
- gosec 0 issues; Trivy 0 fixable HIGH or CRITICAL in the 8 images built
  here.
- Restore drill: PostgreSQL and MinIO volumes deleted and restored in 85 s
  to a verified stack; data written after the backup was lost, as expected
  for dump-based backups.

## 7. Open items, proposed owners and dates

Dates are the plan's milestone weeks, counted from the plan's start; the
product owner should confirm or change them.

| Item | Owner (role) | Target |
| --- | --- | --- |
| Keycloak service accounts (T-003) | Security engineer | Week 8 (M2) |
| Run the Helm chart (`infra/k8s/charts/loop`, statically validated) on an RKE2 cluster with Linkerd, Vault injector and ingress; platform service charts (T-011, OQ-F2) | Platform engineer | Week 8 (M2) |
| Observability: tracing (OpenTelemetry) and alert routing (OQ-I1); metrics and 8 alert rules exist | Platform engineer | Week 8 (M2) |
| ABAC policy set in OPA | Security engineer | Week 12 (M3) |
| Audit chain anchoring, retention, audited actions; GHCR until Harbor (T-015, OQ-H1 to H3) | Security engineer | Week 12 (M3) |
| ClamAV, FFmpeg to HLS, playback | Go engineer (media) | Week 14 (M4) |
| Outbox relay and idempotent consumers; dead-letter queue | Backend lead | Week 14 |
| Help desk and business portals, remaining screens, WCAG 2.2 AA (T-014) | Frontend engineers | Week 18 (M5) |
| Bank connector in sandbox; webhook signatures | Go engineer (integrations) | Week 23 (M6) |
| Live streaming (D-03 decision first) | Architect, Go engineer (media) | Separate phase |
| Production backups (WAL archiving, second site), agreed RPO and RTO | Platform engineer | Week 24 |
| Agree SLOs (OQ-I4; k6 test uses proposed targets); capacity test on production-like hardware; third-party penetration test (ZAP API scan done) | QA automation; security engineer | Weeks 24 to 27 |
| MinIO keep, buy or replace (OQ-F1) | Product owner | Before production |
| Update third-party images with critical findings (test report) | Platform engineer | Next sprint |
| Phone on the LAN against the Compose stack without USB (OQ-I2); web client URLs fixed at image build (OQ-I3) | Platform engineer | Week 8 (M2) |

## 8. Open risks

| Risk | Status |
| --- | --- |
| R-01 Bank sandbox access delayed | Open. Connector registry built; no bank yet |
| R-02 GPU capacity late | Open. No transcoding built yet |
| R-03 Live streaming scope growth | Open. Live kept as its own phase |
| R-04 Security findings late | Reduced: SAST and image scans gate every PR. Open: DAST, pen test, third-party image findings |
| R-05 Data protection rules unclear | Open. No retention decided per data class |
| R-06 MinIO community edition in maintenance | Open (OQ-F1). Built from pinned, patched source meanwhile |

## 9. Lessons learned

1. **Gate by gate with a stop for approval kept scope honest.** Each gate
   ended with a merged PR and tests, so nothing was "almost done".
2. **Test the release path, not only the code.** Image signing runs only on
   main and failed on its first real run (wrong digest). Steps that only
   run after merge need a dry run on pull requests.
3. **Make tools fail loudly.** `mc mirror` exited 0 after copying nothing;
   the backup script now compares counts. Count-based checks belong in
   every backup and migration script.
4. **Pin and patch upstream images early.** Third-party images carried
   hundreds of findings; replacing nginx in the portals with a 28 MB
   distroless server removed a whole class.
5. **Write the authorisation where the data is.** Checking roles in the
   service layer made the security tests simple and caught nothing at the
   gateway that the service did not already refuse.
6. **Generated contracts pay off.** One OpenAPI file drove the server, the
   TypeScript client, Swagger UI, lint rules and 1,221 contract cases.

## 10. Handover acceptance (to be done by the receiving team)

- [ ] The receiving lead runs the deployment guide on a clean machine and
  the platform starts.
- [ ] The receiving team restores a backup from the drill without help.
- [ ] Every open item in section 7 has a confirmed owner and date.
- [ ] Two recorded walkthroughs per area (architecture, API, operations,
  finance) and a two-sprint pairing period.
