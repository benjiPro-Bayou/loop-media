# ADR 0034: Coins: price list, wallets and purchases

- Status: Accepted 2026-12-12 (Sol accepted the release 2 plan defaults
  R2-1 to R2-13, and asked for prices in Ethiopian birr as well as USD)
- Related: Gate A Q4 (no card details at Loop), ADR 0003 (ledger), ADR 0018
  (finance views, OQ-L3), ADR 0020 (LIVE, OQ-L5), release 2 plan
  "Loop release 2 plan: coins, gifts and Shop"

## Context

Release 2 adds coins, which viewers buy and spend on LIVE gifts. Release 1
took no card details and had no payment provider. The provider is not
chosen yet (R2-1, R2-2); users are mainly in Ethiopia, so prices are needed
in birr as well as USD.

## Decision

- **Coins module** (`internal/coins`, schema `coins`): the coin pack price
  list, purchases, provider webhook replay protection, and each user's
  wallet history.
- **Balances live on the ledger.** Coins are posted in ledger currency
  `XLC` (an X code ISO 4217 leaves free): a purchase debits `coin_issue`
  and credits the user's `coin_wallet`. The money paid is posted in the
  price currency: `provider_clearing` debit, the user's `coin_liability`
  (deferred revenue) credit. Both entries are in the same transaction, so
  coins and money cannot drift apart, and the append-only and balance
  triggers of ADR 0003 apply.
- **Price list per currency**, managed by finance (finance role, step-up
  MFA, audited): one active pack per size and currency; retiring a pack
  keeps purchases already started at their price. Starting list (migration
  coins 00001): 70, 350, 700, 1,400, 3,500 and 5,000 coins for 0.99, 4.99,
  9.99, 19.99, 49.99 and 64.99 USD, and for 159, 799, 1,599, 3,199, 7,999
  and 10,399 ETB (160.54 ETB per USD on 11 December 2026, rounded to local
  price points). No live currency conversion: finance sets each price.
- **Purchases go through a provider's hosted checkout.** `POST
  /coins/purchases` returns the provider's `checkout_url`; the coins arrive
  when the provider's signed webhook (`POST /webhooks/payments/{provider}`,
  outside `/v1`, no Loop token) says the payment completed. Loop never sees
  card or mobile-money details. A webhook is applied once (event IDs are
  stored), only to a pending purchase, and only when the paid amount and
  currency equal the purchase; otherwise the purchase fails with
  `amount_mismatch` and no coins move.
- **18 or older** with a birth date on the account to buy coins (422
  `coins-age`).
- **Fake provider until a real one is chosen.** `FakeProvider` signs
  webhooks with HMAC-SHA256 over `"<unix time>.<body>"`
  (`Loop-Signature: t=...,v1=...`, 5-minute tolerance). In the development
  stack its checkout page is `dev-pay` (127.0.0.1:4005) with Pay and Decline
  buttons; the secret is `secret/loop/payments-fake` in Vault. A real
  provider (for Ethiopia, a local gateway that takes mobile money and
  cards; Google Play Billing for coins sold in a Play-listed Android app)
  is one more `Provider` implementation plus its credentials.
- **Finance view** (design F6): `GET /finance/coins` (coins sold, money
  taken and unspent liability per currency, coins in wallets) and the
  finance portal page **Coins and gifts** with the price list.

## Consequences

- Users can hold and buy coins; nothing spends them until LIVE gifts
  (release 2 sprint 2), which move coins to `coins spent`, release the
  matching share of `coin_liability` as revenue and credit the creator.
- Ingress and the development gateway route `/webhooks/payments/` to
  core-api.
- Without a provider configured, `POST /coins/purchases` is a 422
  `coins-unavailable`.

## Open questions

- OQ-C1: Which real provider, and its fees per channel (R2-2)?
- OQ-C2: Refunds and chargebacks after coins were spent (R2-5) come with
  the real provider (sprint 3).
