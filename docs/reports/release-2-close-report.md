# Release 2 close report: coins, gifts and Shop

- Date: 2026-12-12
- Scope: release 2 plan (Claude Doc "Release 2 plan"), defaults R2-1 to
  R2-13 accepted by Sol on 2026-12-12
- Decisions: ADR 0034 to ADR 0038

## What was delivered

| Sprint | Delivered | ADR |
| --- | --- | --- |
| 1 Coins | Coin wallet in the ledger (XLC), packs in USD and ETB, purchases on the payment provider's page (fake provider until a real one is chosen), finance Coins page | 0034 |
| 2 LIVE gifts | Gift catalogue (Rose, Coffee, Star, Rocket), gifts in LIVE chat, creator earnings with a 7-day hold then payee balance, Studio Earnings, help desk coin view | 0035 |
| 3 Refunds and limits | Provider refunds and chargebacks, clawback of gifts still on hold, negative wallets, new-account daily coin limit | 0036 |
| 4 Shop catalogue | Seller applications and moderator review, products with photos (re-encoded JPEG), catalogue and search, Seller Center on the web, admin Shop review | 0037 |
| 5 Orders | Cart, per-seller checkout through the payment provider, stock held for 1 hour, shipping with tracking numbers, auto-delivery after 14 days, returns within 7 days with full refunds, cancellations; phone and web buyer screens; Seller Center Orders and returns | 0038 |
| 6 Settlement and pins | Hourly settlement 7 days after delivery (95% to the seller's payee balance, 5% commission), pinned products on videos and LIVE streams | 0038 |

## How it was tested

- core-api integration tests (PostgreSQL, Redis, NATS, OpenSearch in
  containers) for every money path: coin purchase, gift, refund,
  chargeback, order paid, cancelled, expired, returned, auto-delivered and
  settled, each checking the ledger balances.
- Contract tests (Schemathesis) against the OpenAPI spec: 11,916
  generated requests, all passed.
- Spectral house rules, go vet, gosec, architecture boundary tests.
- Type checks for the web client, admin, finance portals and the phone app;
  Playwright specs for Seller Center, Shop review and the web Shop run in CI.

## Open questions for Sol

| Id | Question | Default in place |
| --- | --- | --- |
| OQ-C1 | Which real payment provider, and its fees per channel | Fake provider; Play Billing for Android if listed on Play |
| OQ-C3 | Should repeated chargebacks block coin purchases | No automatic block; finance sees each one |
| OQ-G1 | Weekly gift rankings and top gifters | Left out of release 2 |
| OQ-SH1 | Prohibited and restricted product categories | Not listable; moderators reject as prohibited item |
| OQ-SH2 | Shipping fees and delivery zones | Price includes shipping; sellers ship inside their country |
| OQ-SH3 | Disputes over declined returns | Buyer opens a help desk ticket |

## Before a public launch

- Replace the fake payment provider with the chosen provider (one more
  `coins.Provider` implementation: checkout, webhook signature, refund) and
  its secrets in Vault.
- Finance to agree how sellers are paid out (same payout flow as creators)
  and the tax treatment of the 5% commission.
- Legal review of the seller terms, returns policy and prohibited items.
