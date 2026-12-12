# ADR 0038: Shop cart, checkout, orders and returns

- Status: Accepted 2026-12-12 (release 2 plan, sprint 5; defaults R2-1 to
  R2-13 accepted by Sol)
- Related: ADR 0034 (coins and the payment provider), ADR 0036 (refunds),
  ADR 0037 (sellers and catalogue)

## Context

Buyers need to pay for products, sellers need to ship them, and both need
a fair way to undo an order. The release 2 defaults: Loop takes a 5%
commission, sellers ship themselves with a tracking number, and the seller
is paid 7 days after delivery.

## Decision

- **Cart** per buyer (`shop.cart_items`), up to 99 of a product, only live
  products and never the buyer's own. `PUT /shop/cart/{product_id}` with
  quantity 0 removes a line.
- **Checkout is per seller**: `POST /shop/orders {seller_id, address}`
  turns that seller's cart lines into one order, because each seller ships
  their own parcel. Prices and titles are copied onto the order lines. The
  stock is taken at once and held for **1 hour**; an unpaid order is then
  cancelled by core-api's hourly job and the stock goes back.
- **Payment** uses the same provider account as coin packs (ADR 0034). The
  provider's checkout reference is `fake_<order id>` with the fake provider.
  Webhooks arrive at the same `/webhooks/payments/{provider}` endpoint; the
  coins module handles its purchases and hands any other checkout to the
  Shop (`coins.WithOtherCheckouts`). A payment for an order that already
  expired is refunded at once; a resent result for a paid order changes
  nothing; an amount that does not match closes the order.
- **Ledger**: a paid order posts provider clearing +total and
  `shop_escrow` (owner = seller) −total. Refunds post the reverse.
- **Settlement**: core-api's hourly job settles delivered orders 7 days
  after delivery when no return is open (a declined return does not hold
  it). Escrow moves to the seller's `payee_liability` (95%, the same balance
  creators are paid out from) and `shop_commission` (5%, rounded to the
  nearest minor unit); the order becomes `completed` and shows the
  commission and payout. After that, returns are closed.
- **Pinned products**: a creator who sells can pin one of their products on
  sale on their own video or LIVE stream (`PUT
  /shop/pins/{videos|streams}/{id}`, one pin each). Viewers see it as a card
  that opens the product; a product taken off sale stops showing. Shown on
  the phone LIVE screen and on the web video and LIVE pages.
- **Order states**: pending_payment → paid → shipped → delivered →
  completed, or cancelled / refunded. The seller ships with a carrier and
  tracking number. The buyer confirms delivery; an order nobody confirms
  counts as delivered **14 days** after shipping.
- **Cancelling**: the buyer can cancel before or after paying, the seller
  once paid; both only before shipping. A paid order is refunded in full
  through the provider and restocked.
- **Returns** within **7 days** of delivery, with a reason (damaged, not as
  described, wrong item, changed mind, other). The seller approves or
  declines (a decline needs a note for the buyer), the buyer sends it back
  with a tracking number, and the seller confirms it arrived, which refunds
  the buyer in full.
- **Privacy**: the shipping address is visible only to the buyer and the
  seller of that order. Other users get 404 for someone else's order.
- **Screens**: phone Shop (screen 20), product page (G2), cart (G3), My
  orders and order detail; web Shop, product, cart and My orders; Seller
  Center **Orders and returns** (design "Seller Center returns").

## Consequences

- Prices include shipping: there is no separate shipping charge yet.
- A provider refund for an order already paid out to the seller is logged
  as an error for finance to recover by hand.

## Open questions

- OQ-SH2: shipping fees and delivery zones (default: sellers include
  shipping in the price and ship only inside their country).
- OQ-SH3: disputes over declined returns (default: the buyer opens a help
  desk ticket; an agent can cancel and refund the order).
