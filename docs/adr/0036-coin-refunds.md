# ADR 0036: Coin refunds, chargebacks and new-account limits

- Status: Accepted 2026-12-12 (release 2 plan, sprint 3; defaults accepted
  by Sol)
- Related: ADR 0034 (coins), ADR 0035 (LIVE gifts)

## Context

A payment provider can refund a coin purchase, and a buyer's bank can take
the money back (a chargeback). By then the buyer may have spent the coins
on gifts, and the creator may have been paid. Stolen cards are the usual
cause, and they mostly hit new accounts.

## Decision

- **Provider events**: `charge.refunded` and `charge.disputed` (a
  chargeback the provider lost), on the same signed webhook as checkouts.
  Only a `completed` purchase is reversed, once (replays are ignored); it
  becomes `refunded` or `charged_back`. Loop refunds whole packs only: a
  partial amount still reverses the purchase and is logged for finance.
- **Coins**, in this order:
  1. coins still in the wallet are taken back;
  2. if the buyer already spent them, gifts they sent whose creator
     earnings are **still on hold** are clawed back, newest first (the
     7-day hold of ADR 0035 exists for this). The creator's diamonds and
     held money go down; history shows `gift_reversed`;
  3. anything left is a **negative wallet**: no gifts until the next
     purchase pays it off. Creators keep earnings already released.
- **Money** (price currency): provider clearing pays back the price, from
  the buyer's unspent-coin liability for the coins still held and, for
  coins already spent, as a reversal of gift revenue. When a later
  purchase pays off a negative wallet, that share of its price is revenue
  at once and only the rest is held as liability.
- **New-account limit** (R2-7): accounts younger than 30 days may buy at
  most 7,000 coins (about 100 USD) per 24 hours, counting pending
  purchases (422 `coins-daily-limit`). `LOOP_COINS_NEW_ACCOUNT_AGE`
  (`720h`, `0` turns it off) and `LOOP_COINS_NEW_ACCOUNT_DAILY_COINS`.
- **Finance**: refunds, chargebacks and money paid back per currency, and
  diamonds taken back from creators, on the Coins and gifts page.

## Consequences

- A refunded buyer cannot keep the gifts' value: the creator loses it only
  while the hold lasts; after that Loop carries the loss as reduced gift
  revenue.
- A negative wallet is visible to the buyer (mobile coins screen) and to
  the help desk.

## Open questions

- OQ-C3: should repeated chargebacks suspend coin purchases for the
  account? Default: no automatic block yet; finance sees each one.
