# ADR 0062: Own videos, lists of videos and people, and blocking

- Status: Accepted
- Date: 2026-12-22
- Builds on: ADR 0016 (moderation), ADR 0042 (settings), ADR 0045 (post options)
- Asked for by Sol on 22 Dec 2026 ("finish all remaining things")

## Decision

1. **Creators delete their own videos** (`DELETE /videos/{id}`) in any
   state. The video is gone for everyone at once: it leaves the feed,
   search and every list, and the media worker deletes the served files.
   There is no undo, and a moderator cannot restore it.
2. **The original file is kept for 30 days**, so a report made just before
   the deletion can still be followed up. An hourly job then has the media
   worker delete it. The row stays, for the audit log and past reports.
3. **Captions can be edited** any time through the existing
   `PATCH /videos/{id}`. The new caption goes through the same safety
   rules as a new post, and search is updated. People mentioned in an
   edited caption are not notified again.
4. **Lists** are cursor pages, latest first:
   - saved videos and blocked accounts: only your own;
   - liked videos: yours, and other people's only when they turned on
     "Show your liked videos" (off by default);
   - followers and following: anyone's, except a private account you do
     not follow, or when either of you blocked the other.
   A video you may no longer watch is left out, so a page can be short.
5. **Blocking and reporting an account** start from its profile. Blocked
   accounts are listed under Settings, Privacy.

## Consequences

- The media worker may now delete from the originals bucket. Installations
  that manage bucket policies by hand must add `s3:DeleteObject` there.
- Coins sent for comments on a deleted video stay with who received them.

## Open questions

- OQ-OV1: whether creators should get a "recently deleted" folder to undo
  a deletion within the 30 days.
