# ADR 0014: Search on OpenSearch, fed by the outbox

- Status: Accepted 2026-12-09 (build team, under the product owner's
  standing instruction to decide technical questions)
- Related: ADR 0001 (modular monolith), ADR 0009 and ADR 0013 (outbox,
  JetStream consumers), ADR 0006 (development stack)

## Context

The app's Discover screen searches people and videos. OpenSearch has been
in the stack since Gate F but unused. PostgreSQL full-text search would
work at first, but the architecture names OpenSearch for search and it
handles fuzzy matching and later ranking better.

## Decision

- **A `search` module with no schema.** It owns two indexes,
  `loop-users-v1` (handle, display name) and `loop-videos-v1` (caption,
  hashtags, creator, publish time). The `-v1` suffix allows a later
  mapping change by building `-v2` and switching.
- **Indexes are filled from events**, by a durable JetStream consumer
  `search-indexer` inside core-api: `user.created` (written when a profile
  is first created), `video.published` (written by `content.Publish`, which
  the media pipeline will call) and `video.removed` (written when a
  moderator removes a video). Writes are idempotent (document ID = entity
  ID), so redelivery is harmless.
- **The index is only a pointer list.** Results are re-read through the
  owning module (users, content) before they are returned, so a removed or
  unpublished video never shows even before the index catches up, and
  every authorization rule stays in the service layer.
- **API**: `GET /v1/search/users` and `GET /v1/search/videos`, signed-in
  users only, `q` 1 to 100 characters, cursor paging newest first
  (`search_after` on time and ID). `#tag` alone matches the hashtag
  exactly (case-insensitive); anything else is a fuzzy match. Queries are
  sent as structured JSON, never as query strings, so user input cannot
  change the query's shape.
- **Connection**: `LOOP_SEARCH_URL`, and in production
  `LOOP_SEARCH_USER`, `LOOP_SEARCH_PASSWORD_FILE` and `LOOP_SEARCH_CA_FILE`
  from Vault (TLS 1.2 or newer, 5-second timeout). In the development
  stack the security plugin is off and the node is on the private network
  only (ADR 0006), because the image's demo certificates do not match the
  service name and the indexes hold no secrets.

## Consequences

- Search results lag writes by the relay interval plus OpenSearch's
  1-second refresh.
- `core-api search-reindex` writes `user.created` and `video.published`
  again for every profile and published video (each module writes its own
  events, in batches of 500). Run it after a restore, a new index version,
  or for data created before search existed.
- Ranking is by recency only. Relevance ranking, sounds and live rooms in
  search come later.

## Open questions

- OQ-S1: Should blocked users be hidden from each other's search results?
  Default applied (2026-12-11): yes. People search leaves out anyone the
  caller blocked or who blocked the caller, and video search leaves out
  their videos (checked per result through social.Blocked, so a page can
  hold fewer items than the limit). The profile is still reachable by
  link.
- OQ-S2: Is a production OpenSearch cluster (3 nodes) in the on-prem
  budget, or should search share nodes with logs?
