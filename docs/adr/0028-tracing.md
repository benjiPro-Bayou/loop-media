# ADR 0028: Distributed tracing

- Status: Accepted 2026-12-11 (build team, applying the recommended default
  for OQ-LG5 and the tracing half of OQ-I1 from the open-decisions document)
- Related: ADR 0013 (outbox and JetStream), ADR 0015 (media pipeline),
  ADR 0025 (logs), ADR 0027 (dead letters)

## Context

Logs (Loki) and metrics (Prometheus) exist, but nothing follows one
request across core-api, the outbox, JetStream consumers and media-worker.
The admin Logs screen can filter by request ID, but a video upload's
scan and transcode run in another process minutes later.

## Decision

- **OpenTelemetry SDK** in core-api and media-worker
  (`internal/platform/telemetry.SetupTracing`). Export is OTLP over HTTP,
  configured only by the standard variables: `OTEL_EXPORTER_OTLP_ENDPOINT`
  (unset means tracing is off and nothing is recorded),
  `OTEL_EXPORTER_OTLP_CERTIFICATE`, `OTEL_TRACES_SAMPLER` and
  `OTEL_TRACES_SAMPLER_ARG`. W3C trace context is the propagation format.
- **HTTP**: every core-api request gets a server span (an incoming
  `traceparent` is continued). Spans are named by method and chi route
  pattern (`GET /v1/videos/{video_id}`), never the raw path, so names stay
  low-cardinality and hold no IDs.
- **PostgreSQL**: pgx query spans (otelpgx) with the SQL text; query
  parameters are never recorded.
- **Across events**: `events.Write` stores the caller's `traceparent` in
  `platform.outbox.trace_context`; the relay sends it as the `traceparent`
  NATS header; every consumer runs its handler in a consumer span
  (`consume <subject>`) that continues that trace. media-worker adds the
  header to its results, so upload, scan, transcode and publish are one
  trace.
- **Logs to traces**: log lines written with a context carry `trace_id`
  and `span_id`, so a line in Loki leads to its trace.
- **Backend**: Grafana Tempo. The dev stack runs Tempo 3.0 as one process
  on the private network with 72 hours of local storage (query
  `GET http://tempo:3200/api/v2/traces/<trace id>` from inside the
  network). Production points the Helm value `platform.otlpEndpoint` at
  the Tempo distributor in the monitoring namespace and samples 10% of
  new traces (parent-based); the existing egress policy already allows
  the monitoring namespace.

## Consequences

- Turning tracing on or off is configuration only; with no endpoint the
  SDK is never started.
- Span data may contain SQL text and route patterns but no request
  bodies, query parameters, tokens or user content.
- A Grafana data source (Tempo plus Loki "derived fields" on `trace_id`)
  is the operator's way to browse traces; the dev stack has no Grafana.

## Open questions

- OQ-TR1: Production sampling rate and Tempo retention (default here 10%
  and the cluster's Tempo settings).
- OQ-TR2: Should the admin Logs screen link a `trace_id` to a trace view,
  and which (Grafana Explore or an in-portal viewer)?
