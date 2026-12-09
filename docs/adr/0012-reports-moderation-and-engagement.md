# ADR 0012: Reports, moderation and engagement

- Status: Accepted 2026-12-09 (build team, under the product owner's
  standing instruction to decide technical questions)
- Related: ADR 0010 (social graph), ADR 0008 (audit log)

## Context

The mobile app has report, follow, like, save and block screens. Until now
they kept state on the device only, and release builds refused to send
reports. These need server APIs before the app can drop its preview data.

## Decision

- **New module `moderation`** with its own schema. `moderation.reports`
  holds who reported what (video, user or comment), the reason, optional
  sub-reason, details (300 characters) and the moment in the video. One
  open report per reporter and target, enforced by a partial unique index;
  a repeat returns the open report.
- **Moderator role** (`moderator`) with step-up MFA, like finance. Every
  decision is written to the audit hash chain and the outbox in the same
  transaction. A decision is final: repeating it is a no-op, a different
  decision is 409.
- **Removing a video** happens in the content module (`content.Remove`,
  moderator only) after the decision commits. If that call fails, repeating
  the same decision retries it.
- **Engagement in the `social` schema**: follows, blocks, likes and saves
  as edge tables, toggled with idempotent `PUT` and `DELETE` (204). Blocks
  remove follows both ways and stop new ones. Likes store the creator so a
  profile's like total is one indexed count.
- **Events**: `user.followed`, `video.liked`, `report.created`,
  `report.decided`, written only when state actually changes.
- **Reporting with "block"** blocks the user or the video's creator after
  the report is stored.

## Consequences

- The help desk portal (T-014) can build its queue screen on these APIs.
- Counts are live `count(*)` queries. Fine for the pilot; ADR 0010's Redis
  counters come in when load tests need them.
- Comment removal and user suspension are not decisions yet; moderators
  mark `action_taken` and act in Keycloak until those APIs exist.

## Open questions

- OQ-M1: Response-time targets for the report queue (for alerting).
- OQ-M2: Whether reporters are notified of outcomes (needs notifications).
