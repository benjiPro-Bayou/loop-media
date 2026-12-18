# ADR 0055: Production platform, staging first, and launch SLOs

- Status: Accepted
- Date: 2026-12-18
- Builds on: ADR 0009 to 0011 (Helm, observability), ADR 0033 (Ceph RGW)
- Decisions D7 and D9 of the implementation plan, accepted by Sol on 18 Dec 2026

## Decision

1. **On-prem RKE2 with Rook Ceph**, built as a staging cluster first and
   then production the same way (`infra/k8s/platform`): CIS profile,
   secrets encryption, etcd snapshots every 6 hours to off-cluster S3;
   Ceph RGW (`CephObjectStore loop`, metadata replica 3, video data
   erasure coded 4+2) replaces MinIO, with the same buckets, expiry rules
   and policies (`buckets.sh`).
2. **Environment values** `infra/k8s/environments/staging.yaml` and
   `production.yaml`; staging uses vendor sandboxes (Chapa test keys, the
   fake SMS sender, a test hash list), production the real ones.
3. **Argo CD** (`infra/k8s/argocd`): project `loop`; staging follows
   `main` with automatic sync; production syncs by hand from the
   `release` tag, by release managers only.
4. **SLOs at 50,000 daily users**: 99.5% availability of `/v1` (no 5xx),
   feed p95 under 300 ms, video start p95 under 2 s. Availability alerts
   use multi-window burn rates (page at 14.4x over 1 h and 5 m; ticket at
   6x over 6 h and 30 m). A 0.3 s histogram bucket was added for the feed
   SLO. Video start is measured by the apps (from the video coming on
   screen to its first frame) and sent as `start_ms` with each view;
   core-api records it in `loop_video_start_seconds` and stores nothing
   per viewer. Rules and promtool tests are in
   `infra/observability/prometheus`; runbook `docs/runbooks/slo.md`.

## Consequences

- `validate.sh` renders the chart with both environments' values and
  checks them against the Kubernetes 1.33 schemas.
- Nothing here has run on real hardware yet: the first staging build is
  the test (OQ-PL1). Host names (`loop.et`) are placeholders until the
  domain is registered (OQ-PL2).

## Open questions

- OQ-PL1: hardware order and data centre for staging and production.
- OQ-PL2: the production domain and TLS issuer.
- OQ-PL3: a second site for disaster recovery (RPO and RTO targets).
