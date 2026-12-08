# ADR 0005: Staff-only API docs, house Spectral rules, Schemathesis in CI

- Status: Accepted (Gate E, 8 December 2026; merged in PR 3 at the product owner's request)

## Context

Gate E asks for Swagger UI at `/docs` for staff only, Spectral linting and
Schemathesis contract tests. The pack's API and security standard requires
problem+json errors, cursor pagination, Idempotency-Key on create and
money-moving endpoints, and a strict Content-Security-Policy. No source says
which staff roles may read the docs or where the docs are hosted.

## Decision

**Docs.** core-api serves Swagger UI at `/docs/` and the versioned contract,
exactly as written (OpenAPI 3.1, as JSON), at `/openapi/v1.json`.

- Both need a bearer token with the `staff` or `admin` realm role and an MFA
  login (`acr` = `mfa`). Anyone else gets 401 or 403 as problem+json.
- Swagger UI 5.36.0 is vendored from `swagger-ui-dist` (pinned in
  `backend/tools/package.json`, copied by `make docs-assets`) and embedded in
  the binary. No CDN, so it works on premises.
- The page runs under `script-src 'self'; style-src 'self'` with no inline
  script. "Try it out" is off by default.
- A browser does not send a bearer token when navigating, so on the admin
  host the ingress puts oauth2-proxy (Keycloak) in front of `/docs` and
  `/openapi` and forwards the access token as `Authorization`. core-api still
  checks the role and MFA itself. That ingress is part of Gate F. Until then,
  staff open the docs with a token, for example through a browser extension
  or `curl`.

**Spectral.** `backend/api/openapi/.spectral.yaml` extends `spectral:oas` with
house rules, all errors: OpenAPI 3.1; global security and no anonymous
operation; every operation documents 401, 429 and a default error; every
error response is `application/problem+json`; every JSON success response has
an example; every POST takes a required `Idempotency-Key` header (a pure,
repeatable state transition may opt out with `x-loop-idempotency: natural`;
payouts never can); every list (a response with `next_cursor`) takes `cursor`
and `limit`; JSON properties are snake_case. Each rule was checked by
breaking the contract on purpose and seeing it fail.

**Schemathesis.** `make test-contract` starts core-api on real PostgreSQL
and Redis (testcontainers) and runs Schemathesis 4.35.2 with every check and
every phase (examples, coverage, fuzzing, stateful) as an admin and finance
user with a fresh MFA login. The seed is fixed. CI runs it as its own job and
keeps the JUnit report. `backend/test/contract/schemathesis.toml` records
the only allowances: 422 for business-rule refusals of well-formed input,
400 for a cursor the server did not issue, and no U+0000 in generated
strings (the API refuses it, as the contract says).

## Consequences

The first Schemathesis run found four real defects, now fixed and covered by
integration tests:

1. A string containing U+0000 caused a 500 (PostgreSQL cannot store it).
   Bodies with U+0000 are now refused with 400.
2. A whole number written as `8028837.0` is an integer in JSON Schema but Go
   refused it. Request bodies are normalised before validation.
3. An undeclared method (TRACE, OPTIONS) returned 404. It now returns 405
   with an `Allow` header, and literal paths win over templated ones.
4. An upload above the environment limit but within the contract was a 400.
   The contract now states the 2 GiB ceiling; above the environment's lower
   limit is 422 `upload-too-large`.

Open follow-up: add OpenAPI links so stateful tests can reach the operations
that need an existing video or payout (they mostly see 404 today).
