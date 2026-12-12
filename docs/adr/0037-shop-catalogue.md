# ADR 0037: Shop sellers and catalogue

- Status: Accepted 2026-12-12 (release 2 plan, sprint 4; defaults accepted
  by Sol)
- Related: ADR 0034 (coins), ADR 0015 (media), ADR 0033 (Ceph RGW)

## Context

Release 2 adds the Shop: users sell physical products, buyers browse and
(next sprint) buy them. The design has the Shop tab, product page and cart
(App Screens 1t, 3b, 3c), Seller Center pages (Products, Returns,
Payouts) and commerce oversight in the admin portal.

## Decision

- **Module** `internal/shop`, schema `shop` (sellers, products). Orders,
  returns and settlement come in later migrations of the same module.
- **Sellers** apply from the web client's **Seller Center** (`/seller`):
  shop name, country they ship from, and currency (USD or ETB, fixed after
  approval). 18 or older. Moderators approve, reject (with a note) or
  suspend sellers in the admin portal's **Shop review**; suspending takes
  every product off sale. Seller Center lives in the web client rather than
  a separate portal: sellers are ordinary users, not staff, so they need no
  staff MFA or role.
- **Products**: title, description, category (fixed list), optional SKU,
  price in the seller's currency, stock, up to 8 photos. Every product is
  reviewed before it goes on sale (draft, in review, live, rejected,
  removed, archived). Price, stock and SKU change at once; a change to what
  buyers read or see sends a live product back to review.
- **Photos** are uploaded through core-api (`POST
  /shop/seller/products/{id}/images`, JPEG or PNG, 5 MB, 4096 px), decoded
  and re-encoded as JPEG so only pixels are stored (no EXIF location, no
  hidden payloads). That is why photos skip the ClamAV scan that videos get.
  They live in the `media` bucket under `products/`, public-read like
  `videos/`; core-api may write and delete there only.
- **Catalogue**: `GET /shop/products` (newest first; title search,
  category, seller), `GET /shop/products/{id}`. Search uses PostgreSQL for
  now; OpenSearch indexing comes when volume needs it.

## Consequences

- One review queue for every product is safe for launch volume; trusted
  sellers could skip review later.
- Prices are per seller currency; there is no conversion for buyers.

## Open questions

- OQ-SH1: prohibited and restricted product categories beyond the fixed
  list (alcohol, medicine, weapons). Default: not listable; moderators
  reject as `prohibited_item`.
