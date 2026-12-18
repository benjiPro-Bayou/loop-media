# ADR 0042: Settings on the server, screen time, family pairing and mentions

- Status: Accepted 2026-12-13 (Sol asked for every item in "Not built yet
  in the apps" to be built; the defaults below were chosen under Sol's
  standing mandate to decide as senior developer)
- Related: ADR 0013 (notifications), ADR 0031 (push), ADR 0041 (profiles)

## Context

The phone's privacy, notification, content-preference, interest and
screen-time settings were kept on the device only, so nothing was
enforced and a second phone started from scratch. Screen time had no
history, family pairing was a mock-up, and @mentions did not reach the
mentioned person's Activity.

## Decision

- **One settings document per user** (`users.settings`, jsonb), read with
  `GET /settings` and replaced with `PUT /settings`. Stored values are
  laid over the defaults, so keys added later keep their default for
  everyone. Values are closed enums; keywords and interests are trimmed,
  lower-cased and de-duplicated (200 keywords, 30 interests, 30 topics).
- **What the server enforces.** Comments (`comments-restricted`), direct
  messages (`messages-restricted`, both who may write to you and your own
  "no one") and mentions; a private account's videos and playlists are
  empty for anyone who does not follow it, and the profile says it is
  private; muted keywords drop matching captions from the For You feed
  (promotions excepted; the cursor still moves past them). Duet, stitch,
  downloads, restricted mode, quiet hours and reminders are applied by the
  apps for now (there are no duet/stitch joins or maturity labels yet).
- **Notification switches control pushes**, not Activity: Activity always
  lists everything, as before. Likes, comments, new followers and mentions
  are checked by the push consumer.
- **Screen time.** The phone reports its running total per UTC day
  (`PUT /wellbeing/usage/{day}`, yesterday to tomorrow only); the server
  keeps the larger value, so repeats are safe. `GET /wellbeing/usage` gives
  14 days and two weekly averages. Days older than 90 are purged hourly.
- **Family pairing.** A parent makes a one-time code (8 characters from an
  alphabet without look-alikes, shown as XXXX-XXXX, stored hashed, valid 15
  minutes, one live code per parent). The teen enters it to pair. A parent
  manages up to 5 accounts; a managed account cannot manage others and vice
  versa. The parent sets a daily limit, restricted mode, DMs off and
  limited search (no people or LIVE results); these sit on top of the
  teen's own settings ("effective" settings), and the parent sees the
  teen's screen time. Either side can unpair; others get 404.
- **Mentions.** `comment.created` now carries the comment body and
  `video.published` the caption. The notifications consumer finds
  `@handles` (3 to 30 characters, at most 20 per text), and notifies each
  person unless they are the author, the creator of the commented video
  (they already get the comment), blocked either way, or their mention
  setting leaves the author out. Notification IDs derive from the event
  and the user, so redelivery is harmless; caption mentions only fire for
  videos published in the last 24 hours, so search re-index replays do not
  repeat them.

## Consequences

- Settings follow the account across phones and the web client can use
  the same API.
- Parent controls are honour-based on the device for limits (the server
  stores and reports; the phone shows the limit screen).

## Open questions

- OQ-ST1: Should parent pairing require age proof for the teen (birthdate
  under 18) and notify the parent when the teen unpairs?
- OQ-ST2: Quiet hours need the user's time zone; the phone applies them
  until the server knows it.
