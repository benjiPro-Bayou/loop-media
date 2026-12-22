# ADR 0059: Editing, deleting, replies, likes and pins on comments

- Status: Accepted
- Date: 2026-12-22
- Builds on: ADR 0012 (engagement), ADR 0013 (notifications), ADR 0042 (mentions), ADR 0057 (automated moderation)
- Asked for by Sol on 22 Dec 2026 ("edit or delete comments")

## Context

Comments could only be written and read. A typo stayed for good, a creator
could not clean up under their own video, and a moderator who upheld a
report on a comment could neither read it nor take it down.

## Decision

1. **Edit.** Authors can change their own comment at any time
   (`PATCH /v1/comments/{comment_id}`). It shows "Edited". The new text
   passes the same safety filter as a new comment. Mentions added by an
   edit notify nobody, so editing cannot be used to ping people.
2. **Delete.** The author, or the creator of the video, can delete a
   comment (`DELETE /v1/comments/{comment_id}`). Its replies go with it.
3. **Kept for moderators.** Deleted comments stay readable to moderators
   for 30 days and earlier texts for 90 days, so abuse cannot be hidden by
   deleting or editing it. An hourly job removes them after that.
4. **Replies** are one level deep: a reply to a reply joins the same
   thread. The author of the top comment is notified (`comment_reply`).
5. **Likes** on comments, and a `top` order: the pinned comment, then most
   liked, then newest. `oldest` stays the API's default; the apps open on
   `top`.
6. **Pin.** The creator can pin one top comment per video. Pinning another
   replaces it.
7. **Blocks.** People who block each other do not see each other's
   comments. Someone the creator blocked cannot comment, reply or like on
   their videos.
8. **Moderation.** `GET /v1/moderation/comments/{comment_id}` gives
   moderators the text, its earlier versions and whether it was deleted.
   Deciding a comment report with `action_taken` removes the comment.

## Consequences

- `comments_count` on a video includes replies and drops when comments are
  deleted.
- Comments that were liked are never re-ranked by who is reading; `top` is
  the same for everyone, apart from hidden blocked people.

## Open questions

- OQ-CM1: whether to limit how long a comment can be edited (now: no limit).
- OQ-CM2: whether comment likes should notify the author (now: no).
