# ADR 0044: Advertiser self-service sign-in

- Status: Accepted 2026-12-13 (ADR 0033 deferred self-service to release
  2; built now as part of "Not built yet in the apps", under Sol's
  standing mandate)
- Related: ADR 0019 (ads operations, billing and categories), ADR 0033

## Context

Only ads ops could register advertisers and submit campaigns. Businesses
had to email Loop and wait for ads ops to type their details in.

## Decision

- **Any Loop account can sign in to the business portal** (with MFA, as
  every portal requires; Keycloak's sign-in page offers registration).
  Accounts with the ads role get the ads operations pages as before;
  every other account gets "Advertise on Loop".
- **`/ads/me`** (GET, POST), **`/ads/me/campaigns`** (GET, POST) and
  **`/ads/me/billing`** (GET): the caller's own advertiser, campaigns and
  money. Step-up MFA is required because they concern money and business
  data. Applying needs an adult birth date on the account (422
  `advertiser-age`), refuses banned categories like ads ops do, and
  makes the caller's own account the advertiser's account, so campaigns can
  only promote the caller's own published videos.
- **Nothing skips review.** New advertisers start with KYB pending and
  ads ops verify them; every campaign starts in review and can only be
  approved for a verified advertiser (unchanged). A rejected business
  cannot submit campaigns (422 `advertiser-rejected`). Top-ups and credit
  lines stay with finance.

## Consequences

- The business portal is no longer staff-only; core-api's role checks on
  the ads ops API are unchanged, so an advertiser sees only their own data.

## Open questions

- OQ-AS1: Should advertisers upload KYB documents in the portal (needs
  document storage and retention rules), and be emailed when KYB or a
  review is decided?
