# ADR 0007: Frontends on one generated client, screens the API supports

- Status: Accepted (Gate G, 8 December 2026; merged in PR 5 at the product owner's request)

## Context

Gate G: build the frontends on the generated API client and match the UI
design ("TikTok-like Platform Design") screen by screen. On 8 December 2026
the product owner chose to build now only the screens the API supports:
sign-in, feed, video with comments and upload on web and mobile, payouts in
the finance portal, connectors in the admin portal, plus the app shells.
Other screens follow their APIs in later sprints.

## Decision

**One workspace, one client.** `frontend/` is an npm workspace.
`@loop/api-client` is generated from `backend/api/openapi/core-api.v1.yaml`
with openapi-typescript and called through openapi-fetch, so every request
and response is typed from the contract. CI fails if the generated file is
out of date (`npm run check-generated`). Errors surface as `ProblemError`
(RFC 9457). Create and money-moving calls send an `Idempotency-Key` that is
kept across retries of the same request.

**Apps.**

| App | Stack | Screens built |
| --- | --- | --- |
| Web client | Next.js 16, standalone server | W1 feed, W2 video and comments, W5 upload |
| Mobile app | Expo SDK 58, expo-router | 01 welcome, 04 feed, 05 comments, 12 post |
| Admin portal | Vite, React | Connectors (no design screen exists; follows the admin board's layout) |
| Finance portal | Vite, React | Payouts, after F2 settlement run (request, maker-checker approval) |

Design tokens, fonts and components live in `@loop/ui` (dark consumer
theme, light staff theme). Fonts and icons are self-hosted from npm, with
no CDN, so pages work on premises under a strict CSP.

**Sign-in.** OIDC authorization code with PKCE against Keycloak, public
clients, no secrets in any app. Browser tokens are kept in memory only. The
mobile app keeps the refresh token in the OS keystore (SecureStore). Staff
portals ask for `acr=mfa` (OTP), and Keycloak's client default enforces it;
the portal checks the role for display, and core-api enforces role and
step-up on every call.

**Security headers.** The web client sends a per-request nonce CSP
(`script-src 'self' 'nonce-…' 'strict-dynamic'`). The portals are static
files served by a small Go static server (`backend/cmd/static-server`,
since [ADR 0008](0008-security-sprint.md); nginx-unprivileged at Gate G) with `script-src 'self'` and no inline
script. All apps send `frame-ancestors 'none'`, `nosniff` and a referrer
policy. The portals read public settings (API URL, issuer, client ID) from
`/config.json`, rendered by the static server from `LOOP_*` variables, so one image
serves every environment.

**Containers.** `frontend/Dockerfile` builds the web client on distroless
Node.js as user 65532, and the portals on distroless/static as user 65532 (ADR 0008).
All run with a read-only root filesystem and are part of `compose.dev.yml`
on ports 3000 to 3002. The mobile app is not a container; its web build is
used for end-to-end tests.

**Tests.** Unit tests (Vitest) for the client, money conversion and the
connector form. Browser end-to-end tests (Playwright) run in CI against the
running compose stack: creator upload, publish, comment and feed on web and
mobile; admin connector with Vault-reference-only secrets; payout request,
self-approval refused, approval by a second finance user.

## What the API does not support yet, shown honestly

- Video playback, counts, likes, saves and shares: placeholders until the
  media pipeline (S7) and engagement APIs (S6).
- Creator names and avatars: a short label from the creator ID until
  profiles (S6).
- Payouts: there is no list or settlement-run endpoint, so the finance page
  shows payouts handled in the session and approves any payout by ID.
- Connectors: submit, approve, activate and test calls wait for their
  endpoints.
- Sign-in with Apple or Google, and self-registration, are not enabled in
  Keycloak; the welcome screen offers phone or email only.

## Consequences

- Each new API feature adds screens without new plumbing: regenerate the
  client and build the page.
- Next.js public settings are fixed at build time; the web image takes them
  as build arguments.
- The development-only helpers (`dev-publish.sh`, `dev-credit.sh`,
  `dev-reset-otp.sh`) must never reach a deployment; they live under
  `infra/compose/` only.
