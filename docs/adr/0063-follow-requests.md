# ADR 0063: Private accounts approve their followers

- Status: Accepted
- Date: 2026-12-22
- Builds on: ADR 0042 (settings), ADR 0056 (For You ranking), ADR 0062 (lists)
- Asked for by Sol on 22 Dec 2026 ("finish all remaining things")

## Context

Anyone could follow a private account at once and so see its videos. Its
videos also still appeared in For You, search, sound pages and direct
links; only the profile hid them.

## Decision

1. **Following a private account asks first.** `PUT /users/{id}/follow`
   answers 202 instead of 204 and the profile has `viewer_requested`.
   Unfollowing withdraws the request.
2. **The owner answers** under `/users/me/follow-requests`: accept or
   decline. Declining is silent, and the person may ask again. The owner
   gets a `follow_request` notification; the person let in gets
   `follow_accepted`. Both follow the "New followers" switch.
3. **Making the account public accepts everyone waiting.** Making it
   private keeps the followers it has; the owner can remove any of them
   (`DELETE /users/me/followers/{id}`), silently. A block also withdraws
   requests, both ways.
4. **A private account's videos are for its followers everywhere**: the
   feed, search, sound pages, playlists, liked and saved lists, direct
   links, comments, likes, and Duet and Stitch. The content module asks
   the social module (`Config.Hidden`), so one rule covers them all.
   Moderators still see everything. A page of a list can be short.

## Consequences

- Media files are served by unguessable address, as before: someone who
  kept a file's address from when they could watch it can still open it.
- An advertiser whose account is private has its ads skipped, since most
  viewers may not watch the video.
- LIVE is separate: "Followers only" is chosen per stream (ADR 0020).

## Open questions

- OQ-FR1: whether requests should expire. They wait until answered.
