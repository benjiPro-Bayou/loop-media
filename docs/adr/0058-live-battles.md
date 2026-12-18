# ADR 0058: LIVE battles

- Status: Accepted
- Date: 2026-12-18
- Builds on: ADR 0020 (LIVE), ADR 0035 (gifts), ADR 0040 and 0048 (phone LIVE, reconnect)
- Decision D8 of the implementation plan (release 3), accepted by Sol on 18 Dec 2026

## Decision

1. **Invite.** A host who is LIVE picks another LIVE stream (both must be
   watchable by everyone, not blocked either way) and a length of 1, 3 or
   5 minutes: `POST /v1/live/streams/{stream_id}/battles`. A stream has at
   most one invite or battle at a time (409 otherwise; both streams are
   locked in id order so two invites cannot cross).
2. **Answer.** The invited host accepts or declines within 30 seconds; the
   inviting host can cancel: `POST /v1/live/battles/{battle_id}/answer`.
   Accepting starts the battle at once (`battle.started`). Unanswered
   invites expire.
3. **Score.** Every gift sent to a stream while its battle runs adds the
   gift's coins to that side (inside the gift announcement, so the chat
   line and the score move together). Gifts are charged and paid exactly
   as before; a battle changes nothing in coins or earnings.
4. **End.** A core-api job every 2 seconds ends battles whose time is up,
   or whose either stream stopped being LIVE, and records the winner
   (higher score, or a draw) with `battle.ended`.
5. **Watching.** `GET /v1/live/streams/{stream_id}/battle` gives viewers
   and hosts the invite, the running battle with both playlists and
   scores, or the result for a minute after it ends; apps poll it every
   2 seconds. Viewers see both hosts side by side with a score bar and
   countdown; hosts get a panel on the on-air screen to start, answer and
   follow a battle, with the score bar.

## Consequences

- Each viewer plays two LL-HLS streams during a battle (about twice the
  bandwidth for those minutes); the media server load is unchanged.
- No new personal data; battles reference streams and hosts only.

## Open questions

- OQ-LB1: show the opponent's camera inside the host's own stream (one
  composited video for viewers) instead of two players; needs server-side
  mixing.
- OQ-LB2: push battle updates over the realtime channel instead of polling
  once it carries LIVE events.
- OQ-LB3: rematches, battle history on profiles and leaderboards.
