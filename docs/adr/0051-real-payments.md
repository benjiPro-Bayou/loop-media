# ADR 0051: Real payments: Chapa for web and Shop, Google Play for Android coins

- Status: Accepted
- Date: 2026-12-18
- Builds on: ADR 0034 (coins), ADR 0036 (refunds), ADR 0038 (Shop orders)
- Decision D1 of the implementation plan, accepted by Sol on 18 Dec 2026

## Context

Coins and Shop orders ran on the fake provider only. Launch is Ethiopia
first (D12): buyers pay in birr by card, telebirr or CBE Birr, and the
Android app will be listed on Google Play, whose policy requires Play
Billing for digital goods bought in the app.

## Decision

1. **Chapa** (`coins.ChapaProvider`, provider name `chapa`) takes ETB card
   and mobile-money payments for coin packs bought on the web and for all
   Shop orders. Hosted checkout: `POST /v1/transaction/initialize` with
   `tx_ref = loop-<purchase id>`; Loop never sees card or wallet details.
2. **Webhooks are verified twice.** The body HMAC (`X-Chapa-Signature`,
   hex HMAC-SHA256 with the webhook secret) is checked, and a successful
   payment is then confirmed with `GET /v1/transaction/verify/{tx_ref}`
   (`coins.Confirmer`); the verified amount and currency are what Loop
   books. If Chapa cannot be reached the webhook answers 503 so Chapa
   retries. Refunds use `POST /v1/refund/{tx_ref}`; refund and reversal
   webhooks reverse the purchase as in ADR 0036.
3. **Google Play Billing** for coin packs in the Android app. Play
   products are `coins_<coins>` and map to the active **USD** pack with
   that many coins; Loop books the USD price (Google settles in USD).
   `GET /v1/coins/packs` sets `play_product_id` on those packs only when
   the server has Play configured, so the app falls back to the hosted
   checkout otherwise.
4. **The server owns the purchase.** The app (local Expo module
   `modules/loop-billing`, Play Billing Library 8) launches the purchase
   with `obfuscatedAccountId = sha256("loop-play:" + user id)` and sends
   the token to `POST /v1/coins/play-purchases`. core-api checks it with
   the Play Developer API (service account), refuses another account's
   purchase, pending (409) and cancelled ones, credits the coins once
   (`google_play:<orderId>` in provider events, `provider_ref` = token)
   and consumes it. Retrying is safe; a 503 means "try again". The app
   never consumes, so a purchase Loop never credits is refunded by Google
   after three days. Age (18+) and the new-account daily limit apply
   before crediting.
5. **Play refunds and chargebacks** come from the voided purchases list,
   read hourly for the last 7 days (`SyncPlayVoided`); voided reason 7 is
   a chargeback, anything else a refund.
6. **Configuration.** `LOOP_CHAPA_SECRET_KEY_FILE`,
   `LOOP_CHAPA_WEBHOOK_SECRET_FILE`, `LOOP_CHAPA_CALLBACK_URL`,
   `LOOP_CHAPA_RETURN_URL` (and `LOOP_CHAPA_BASE_URL` for tests) turn on
   Chapa in place of the fake provider; `LOOP_PLAY_PACKAGE` and
   `LOOP_PLAY_SERVICE_ACCOUNT_FILE` turn on Play. Helm values
   `platform.chapa`, `platform.playPackage`, Vault paths `vault.chapaPath`
   and `vault.playPath`, and an egress policy for both. Development and CI
   keep the fake provider and a fake Play API.

## Consequences

- Real money needs only accounts and keys: a Chapa merchant account
  (secret key and webhook secret) and a Play Console app with the
  `coins_*` in-app products and a linked service account.
- Shop orders and web coin packs in USD also go through Chapa, which
  takes USD cards.
- Play coin prices shown in the app are Google's local prices; finance
  sees Play sales under USD.

## Open questions

- OQ-PAY1: Play's availability for buyers in Ethiopia. If Play cannot
  charge Ethiopian buyers, should the Android app sell coins through Chapa
  (a policy question for Google's alternative billing rules)?
- OQ-PAY2: Real-time developer notifications (Pub/Sub) instead of the
  hourly voided list, if refunds must reverse faster than an hour.
- OQ-PAY3: Chapa settlement reports into finance reconciliation.
