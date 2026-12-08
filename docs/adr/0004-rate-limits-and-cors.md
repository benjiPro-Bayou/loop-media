# ADR 0004: Per-user rate limits in Redis, CORS allowlist per portal

- Status: Accepted. The product owner approved 300 requests a minute per user on 8 December 2026; revisit after the load test (sprint S12)

## Context

The pack requires RateLimit-Limit, RateLimit-Remaining and RateLimit-Reset on
every response and Retry-After on 429 and 503. The architecture puts per-IP
limits at the edge and per-user limits in Redis inside core-api. No source
gives the limit values.

## Decision

- core-api counts requests per user in a fixed window in Redis, shared by all
  replicas. The approved limit is 300 requests a minute per user, the
  default of `LOOP_RATE_LIMIT` and `LOOP_RATE_WINDOW`. Operators change it
  through config, not code.
- Requests that fail authentication carry no RateLimit headers from core-api,
  because there is no user to count against; the edge per-IP limit covers
  them. `/healthz` and `/readyz` are not limited.
- If Redis is unreachable, requests are allowed (fail open) and the headers
  are omitted, so a cache outage cannot take the API down.
- CORS echoes only exact origins from `LOOP_CORS_ORIGINS`; `*` is ignored.
  Preflights are answered before authentication.

## Consequences

The "every response" rule holds for authenticated API responses. The gaps
above are deliberate and listed here so the security review can accept or
change them.
