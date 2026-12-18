# Runbook: launch SLO alerts

Alerts: `AvailabilitySLOFastBurn` (page), `AvailabilitySLOSlowBurn`,
`FeedLatencySLO`, `VideoStartSLO` (tickets). SLOs are in ADR 0055.

| SLO | Target | Measured by |
| --- | --- | --- |
| Availability | 99.5% of `/v1` requests without a 5xx, over 30 days | `loop_http_requests_total` |
| Feed latency | p95 of `GET /v1/feed*` under 300 ms | `loop_http_request_duration_seconds` |
| Video start | p95 under 2 s from a video coming on screen to its first frame | `loop_video_start_seconds` (apps report it with views) |

## Fast burn (page)

The month's error budget is going 14x too fast: at this rate it is gone in
about two days.

1. Open Grafana "core-api" and find the routes with 5xx
   (`sum by (route) (rate(loop_http_requests_total{code=~"5.."}[5m]))`).
2. If one dependency is down (database, Redis, NATS, OpenSearch, Ceph),
   follow its runbook; `core-api-not-ready.md` covers the readiness checks.
3. If it started with a deploy, roll back in Argo CD (History and
   rollback on `loop-production`), then investigate.
4. Post in the incident channel every 30 minutes until the burn rate is
   back under 1.

## Slow burn (ticket)

A steady error rate around 3%. Find the route and error in Loki
(`{service="core-api"} |= "level=ERROR"`) and fix it within the week.

## Feed latency

Check database load (CloudNativePG dashboard: slow queries, locks) and
OpenSearch latency. The feed reads ranked candidates from PostgreSQL; a
missing index after a migration is the usual cause.

## Video start

Usually the media path, not core-api: check Ceph RGW latency and error
rate, the ingress for `media.*`, and whether one network (by country or
carrier in the analytics) is slow. Large first segments after a
transcoder change also slow starts: renditions should start with a 2 s
segment.
