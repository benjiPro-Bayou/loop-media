# ADR 0035: LIVE gifts and creator earnings

- Status: Accepted 2026-12-12 (release 2 plan defaults R2-3, R2-4, R2-13,
  accepted by Sol)
- Related: ADR 0034 (coins), ADR 0020 (LIVE), ADR 0018 (finance views,
  OQ-L3), ADR 0017 (help desk, OQ-D2), ADR 0021 (analytics, OQ-AN5)

## Context

Users can buy coins (ADR 0034). Release 2 lets viewers spend them on gifts
during LIVE streams and pays creators their share through the existing
payee balances and maker-checker payouts.

## Decision

- **Gift catalogue** (`coins.gifts`): Rose 1, Coffee 5, Star 20, Rocket 99
  (the design's gift sheet), Crown 299 and Galaxy 999 coins. Icons are
  Material Symbols names.
- **Sending** (`POST /live/streams/{id}/gifts`, 1 to 99 at once, idempotent):
  only on a LIVE stream the sender may watch, never their own. In one
  transaction: coins move from the sender's `coin_wallet` to `coin_spent`
  (XLC); the matching share of the sender's `coin_liability` in each
  currency they paid in (liability x coins spent / coins held) becomes
  `gift_revenue`; the creator's share moves from `gift_creator_share` to
  their `earnings_hold`. The gift is then posted to the stream's chat
  (`LiveChatMessage.gift`), so every viewer sees it.
- **Creator share**: 1 coin = 1 diamond = 0.005 USD (half a US cent, 50%
  after store fees, R2-3). Per creator, the ledger always holds
  floor(diamonds x 0.5) cents: each gift posts the change in that figure
  (`coins.creator_totals`), so many 1-coin Roses lose no cent to rounding.
- **Hold**: 7 days (`LOOP_GIFT_EARNINGS_HOLD`, 0 in the development
  stack). core-api's hourly job moves due earnings from `earnings_hold` to
  `payee_liability`, with the same running-total rule. From there finance
  pays with the existing payouts (ADR 0003, maker-checker).
- **Creators** see diamonds, earnings on hold, released and available
  (`GET /coins/earnings`) and recent gifts (`GET /coins/earnings/gifts`) in
  Studio, Analytics, **Earnings** on the web.
- **Apps**: the phone app gets a **Coins** screen (balance, packs in ETB
  and USD, history; Settings, Coins) and the gift bar in LIVE; the web LIVE
  page gets the gift bar. Buying opens the provider's page in an in-app
  browser and polls the purchase.
- **Finance**: the Coins and gifts page adds gifts sent, coins spent, the
  creators' share and earnings on hold.
- **Help desk** (OQ-D2 default): `GET /helpdesk/requesters/{id}/coins`
  shows a customer's balance, latest history and purchases, read-only,
  support role with step-up MFA, recorded in the audit log.

## Consequences

- Creator gift earnings are a USD payee balance, paid like any payout.
  Payouts in birr need finance to enter the rate (R2-8).
- Refunds and chargebacks (sprint 3) can reverse earnings still on hold;
  after the hold they are a platform loss (R2-5).
- The new-account daily spend limit (R2-7) comes with sprint 3.

## Open questions

- OQ-G1: Weekly gift rankings and top gifters per stream are left out of
  release 2.
