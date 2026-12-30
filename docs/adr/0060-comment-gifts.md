# ADR 0060: Gifts for comments

- Status: Accepted
- Date: 2026-12-22
- Builds on: ADR 0034 (coins), ADR 0035 (gifts), ADR 0036 (refunds and limits), ADR 0059 (comment tools)
- Asked for by Sol on 22 Dec 2026 ("give gift for best commenter")

## Decision

1. **Who sends.** Only the creator of the video, for someone else's
   comment or reply on it: `POST /v1/comments/{comment_id}/gifts` with a
   gift from the same catalogue as LIVE.
2. **Who receives.** The comment's author, who must have confirmed a date
   of birth of 18 or older. Loop reads it from Keycloak, the only place that
   keeps it (ADR 0020). "Under 18" and "no date of birth" get the same
   answer, so a refusal does not reveal which it is.
3. **The best commenter.** The app suggests the most liked comment by
   someone else that has no gift yet ("Reward your best commenter"). The
   creator can pick any other comment instead. Loop never sends a gift on
   its own.
4. **Money.** The same ledger entries as a LIVE gift: coins leave the
   sender's wallet, and the author earns one diamond per coin with the same
   7-day hold, claw-back on refunded purchases, new-account limits and
   payouts. `coins.gift_sends` has either a stream, or a video and comment.
5. **Shown to everyone.** The comment carries the most valuable gift and
   how many there are. The author is notified (`comment_gift`).
6. **Deleting the comment** changes nothing about the money: the author
   keeps what they earned.

## Consequences

- Any adult who comments can now have earnings, not only creators. They see
  and withdraw them where creators do.
- If Keycloak cannot be reached, comment gifts fail and no coins move.

## Open questions

- OQ-CG1: whether viewers, not only the creator, may gift a comment.
- OQ-CG2: whether age needs a stronger check than a stated date of birth
  before the first payout (the same question as for LIVE gifts).
