# API reference

Audience: frontend engineers and partners.

## Where it is

| What | Where |
| --- | --- |
| Contract (source of truth) | [`backend/api/openapi/core-api.v1.yaml`](../../backend/api/openapi/core-api.v1.yaml), OpenAPI 3.1, version `1.0.0-alpha.1` |
| Swagger UI | `http://localhost:8080/docs/` on the development stack. Staff only: sign in with a `staff` user and OTP (ADR 0005) |
| Versioned spec as served | `http://localhost:8080/openapi/v1.json` (same sign-in) |
| Generated TypeScript client | `frontend/packages/api-client` (`@loop/api-client`), regenerated from the contract |
| Generated Go server | `backend/cmd/core-api/api` (oapi-codegen; CI fails if it is out of date) |

Production must never serve the docs without sign-in; the gateway sends
`/docs` and `/openapi` through oauth2-proxy, and core-api checks the staff
role and MFA again.

## Operations (v1)

| Method and path | Purpose | Who |
| --- | --- | --- |
| `GET /v1/users/me` | Current user; created on first call | Any signed-in user |
| `POST /v1/videos/uploads` | Start an upload; returns a presigned PUT URL. Idempotency-Key | Any signed-in user |
| `GET /v1/videos/{video_id}` | One video | Any signed-in user (unpublished: creator only) |
| `POST /v1/videos/{video_id}/complete` | Confirm the upload; size is checked against the stored object | The creator |
| `GET /v1/feed` | Published videos, cursor-paged | Any signed-in user |
| `GET /v1/videos/{video_id}/comments` | Comments, cursor-paged | Any signed-in user |
| `POST /v1/videos/{video_id}/comments` | Add a comment. Idempotency-Key | Any signed-in user |
| `POST /v1/payouts` | Request a payout. Idempotency-Key | `finance` role, OTP within 5 minutes |
| `POST /v1/payouts/{payout_id}/approve` | Approve a payout; approver must differ from requester. Idempotency-Key | `finance` role, OTP within 5 minutes |
| `GET /v1/admin/connectors` | List connectors, cursor-paged | `admin` role |
| `POST /v1/admin/connectors` | Create a connector. Idempotency-Key | `admin` role |
| `POST /v1/admin/connectors/{connector_id}/versions` | Save a draft version; secrets only as `vault:` references. Idempotency-Key | `admin` role |
| `GET /v1/users/{user_id}` | Profile with follower, following and like counts, and whether the caller follows or blocks them | Any signed-in user |
| `GET /v1/users/{user_id}/videos` | A creator's published videos, cursor-paged (the creator also sees their own drafts) | Any signed-in user |
| `PUT` / `DELETE /v1/users/{user_id}/follow` | Follow or unfollow. 204, repeat-safe. Refused (403) if either side blocked the other | Any signed-in user |
| `PUT` / `DELETE /v1/users/{user_id}/block` | Block (also removes follows both ways) or unblock. 204, repeat-safe | Any signed-in user |
| `PUT` / `DELETE /v1/videos/{video_id}/like` | Like or unlike a published video. 204, repeat-safe | Any signed-in user |
| `PUT` / `DELETE /v1/videos/{video_id}/save` | Save or unsave a published video. 204, repeat-safe | Any signed-in user |
| `GET /v1/videos/{video_id}/stats` | Like, comment and save counts, and the caller's own like and save | Any signed-in user |
| `POST /v1/reports` | Report a video, user or comment; optional block. A repeat while open returns the open report. Idempotency-Key | Any signed-in user |
| `GET /v1/reports/mine` | The caller's reports and their outcomes, cursor-paged | Any signed-in user |
| `GET /v1/moderation/reports?status=` | Report queue (default `open`), oldest first, with reporter | `moderator` role, OTP within 5 minutes |
| `GET /v1/notifications` | The caller's activity (follows, likes and comments on their videos, report outcomes), cursor-paged. Filled from events, so an item can take a moment | Any signed-in user |
| `GET /v1/notifications/unread` | Unread count, for the Inbox badge | Any signed-in user |
| `POST /v1/notifications/read` | Mark all read. Repeat-safe | Any signed-in user |
| `GET /v1/conversations` | The caller's conversations with messages, most recent first, with the last message and unread flag | Any signed-in user |
| `POST /v1/conversations` | Open (or get) the conversation with a user. Refused if either blocked the other. Repeat-safe | Any signed-in user |
| `GET /v1/conversations/{id}/messages` | Messages, newest first, cursor-paged | Members only (others get 404) |
| `POST /v1/conversations/{id}/messages` | Send a message (1 to 1000 characters). Idempotency-Key | Members only; refused if either blocked the other |
| `POST /v1/conversations/{id}/read` | Mark the conversation read. Repeat-safe | Members only |
| `POST /v1/moderation/reports/{report_id}/decision` | Decide `action_taken` or `no_violation`; a video is removed on `action_taken`. Audited. Idempotency-Key | `moderator` role, OTP within 5 minutes |

## Rules every operation follows

- **Auth:** `Authorization: Bearer <access token>` from Keycloak realm
  `loop`, audience `core-api`. Missing or invalid: 401. Wrong role or stale
  MFA: 403.
- **Errors:** `application/problem+json` (RFC 9457) with `type`, `title`,
  `status`, `detail`, `instance`; validation errors add `errors[]` with the
  field and message. Internal details are never returned.
- **Lists:** cursor pagination. Pass `limit` (clamped to 1 to 100) and the `next_cursor`
  from the previous page as `cursor`. Cursors are opaque.
- **Creates and money:** `Idempotency-Key` (a UUID) is required. Repeating a
  key with the same body returns the first response; with a different body
  returns 422, and while the first request is still running, 409.
- **Bodies:** `Content-Type: application/json`; anything else is 415.
- **Rate limit:** 300 requests a minute per user. Every response carries
  `RateLimit-Limit`, `RateLimit-Remaining` and `RateLimit-Reset`; 429 adds
  `Retry-After` (ADR 0004).
- **Headers:** every response carries the security headers in the project
  pack's section 4 and an `X-Request-ID` (echoed if valid, else generated).
  Quote it when reporting a problem.

## Changing the API

1. Edit the contract first and get it reviewed.
2. `cd backend && make generate` (server and queries) and regenerate the
   TypeScript client (`npm run generate -w @loop/api-client`).
3. `make lint` runs Spectral with the house rules: every operation needs an
   example, an error response, a security requirement; POST needs
   Idempotency-Key; lists need cursor pagination.
4. `make test` runs unit, integration and Schemathesis contract tests.
