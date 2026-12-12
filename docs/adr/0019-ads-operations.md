# ADR 0019: Ads operations (business portal)

- Status: Accepted 2026-12-09 (build team, under the product owner's
  standing instruction to decide technical questions)
- Related: design board "Ops portals" screen O2 Ads ops, Gate A Q5 (ads
  ops becomes the business portal), ADR 0008 (audit log), ADR 0016 (admin
  Trust & Safety, same review pattern)

## Context

Gate A placed the design's Ads ops screen in its own business portal. No
ads service existed: no advertisers, no campaigns and no review workflow.
The design's O2 screen shows KPI tiles, a creative review queue with
Approve / Reject, advertisers with a KYB count, campaigns, a "Billing &
credit" tab with credit lines and utilisation, and a "Brand safety" tab.

## Decision

- **New module `ads`** (schema `ads`):
  - advertisers: name, category, country, the Loop account whose videos
    it may promote (one advertiser per account), and business
    verification (KYB) status pending / verified / rejected with a note;
  - campaigns: advertiser, name, format (`spark` promotes the account's
    own organic post, `in_feed` is a separate ad slot), the promoted
    video, https landing page, countries, minimum age, budget (currency
    and minor units, no floating point), start and end dates, and a review
    status in_review / approved / rejected / paused with reason and note.
- **API** under `/ads/*` (new realm role `ads`, step-up MFA, checked in the
  service layer): list, register and read advertisers; record the KYB
  decision; list, submit and read campaigns; review (approve, reject with a
  reason, pause); figures for the KPI tiles. Creates and decisions take an
  `Idempotency-Key`. Every create and decision is in the audit log
  (`advertiser.created`, `advertiser.kyb_decided`, `campaign.created`,
  `campaign.reviewed`).
- **Safe defaults written into the rules:**
  - Only a published video of the advertiser's own account can be
    promoted (422 otherwise), so ads cannot borrow other creators' work.
  - Ads never target anyone under 18 (`min_age` 18 to 99).
  - A campaign can only be approved for a KYB-verified advertiser (422).
  - Allowed changes: in review to approved or rejected; approved to
    paused; paused to approved or rejected. Rejected is final (409).
  - Financial services and health are flagged as restricted categories
    for reviewers; they are not blocked.
- **Business portal** (`frontend/apps/business-portal`, port 3004,
  Keycloak client `business-portal`): KPI tiles; Creative review cards
  that play the promoted video (HLS) with Approve and Reject (reason and
  note); Advertisers with registration and Verify / Reject; Campaigns with
  a status filter, Pause / Resume and a new-campaign form. The dev `staff`
  user has the `ads` role.

## Consequences

- Ads ops can onboard an advertiser and take a campaign from submission to
  a decision, with an audit trail, before any ad is served.
- Not built, because the services behind them do not exist yet: the
  design's Billing & credit tab (invoices, credit lines, utilisation,
  overdue accounts), the Brand safety tab, the global search box, pacing
  and spend, and advertiser self-service. Ad delivery in the feed was
  added later (see "Ad serving" below).
  The tabs are left out rather than shown empty.
- Budgets were recorded but not charged until billing was decided; see
  "Billing and categories" below (OQ-A1, 2026-12-12).

## Ad serving (2026-12-11, OQ-A2 and OQ-A3 defaults)

Applied with the recommended defaults from the open-decisions document,
until the owners decide otherwise:

- **Frequency.** `GET /feed` inserts one promoted video after every 8
  organic videos, never as the first or last item of a page. A campaign
  is shown at most once per page and at most 3 times a day to the same
  viewer (`ads.impressions`, one row per campaign, viewer and UTC day,
  purged after 30 days by the analytics purge job). Least-served
  campaigns go first.
- **Eligibility.** Only approved campaigns of verified advertisers, inside
  their dates, whose video is published. Viewers must be 18 or older and
  at least the campaign's minimum age, and their country must be in the
  campaign's countries. Age and country come from the Keycloak user
  profile attributes `birthdate` and `country` (token claims); a viewer
  without either sees no ads. No other profile data is used.
- **Brand safety.** A slot is skipped when either neighbouring video has
  an open report. A campaign may list up to 20 `excluded_tags`; it is not
  placed next to a video whose caption carries one of those hashtags.
- **Clients.** `Video.promotion` (campaign, advertiser name, landing URL)
  marks a promoted item. Web and mobile show "Sponsored" in place of the
  time and a "Learn more" link (`rel="sponsored"`). The business portal's
  new-campaign form takes the excluded hashtags.
- Still open: creator allow/block lists, category exclusions, pacing and
  spend against budget, and consent rules for targeting per country.

## Billing and categories (2026-12-12, OQ-A1 and OQ-A5, ADR 0033)

Sol accepted the recommended defaults on 2026-12-12.

- **Prepaid by bank transfer.** Finance records each transfer received
  as a top-up (`POST /ads/advertisers/{id}/top-ups`, Idempotency-Key,
  bank reference): debit `bank_clearing`, credit the advertiser's
  `advertiser_balance` account on the payments ledger. Loop never
  collects card details, so PCI DSS stays out of scope.
- **Credit lines.** Only verified advertisers (KYB) get one. One finance
  user sets the limit (`POST .../credit-limit-requests`), a different
  finance user approves it (`POST /ads/credit-limit-requests/{id}/approval`,
  403 for the same user), as with payouts. One pending request per
  advertiser and currency; 0 removes the line; at most 100 million in
  major units. `GET .../billing` shows funds, credit line, reserved,
  spent, available and any pending request per currency, to ads ops and
  finance (step-up MFA).
- **Reserve and spend.** Approving a campaign reserves its unspent budget:
  debit `advertiser_balance`, credit the campaign's `ad_reserve`. When
  funds plus credit line do not cover it, approval fails with 422
  `insufficient-funds`. The budget is recognised as `ad_revenue` evenly
  over the campaign's days. Pausing recognises the days so far and
  returns the rest; the hourly job in core-api recognises the whole
  remaining reserve once the last day has passed. Each step is a balanced
  journal entry (`ad_reserve`, `ad_spend`, `ad_release`) and top-ups and
  credit lines are in the audit log.
- **Categories.** Banned, refused with 422 `banned-category`: gambling,
  crypto, weapons, adult, tobacco and vaping. Restricted, shown to
  reviewers: alcohol (adults only, never to a country in
  `LOOP_ADS_ALCOHOL_BLOCKED_COUNTRIES`, 422 `restricted-category`),
  financial services (a licence number is required, checked at KYB) and
  health and pharmacy. Legal confirms the per-country list before launch.
- Still open: OQ-A6, whether spend should follow delivered impressions
  (CPM) rather than flight time once pacing exists; invoices and
  statements for advertisers; matching `bank_clearing` against the bank
  statement in reconciliation.

## Open questions

- OQ-A1: Billing: prepaid, invoiced on credit lines, or card? Who sets
  credit limits, and do ad charges post to the double-entry ledger?
  (Gate A Q4 left card collection open.)
- OQ-A2: Brand safety: which controls (category exclusions, creator
  allow/block lists, adjacency to reported videos) and who owns them?
- OQ-A3: Ad serving: how often ads appear in the feed, frequency caps,
  and how targeting by country and age uses profile data (consent).
- OQ-A4: Advertiser self-service: will advertisers sign in to the business
  portal themselves, or is onboarding always done by ads ops?
- OQ-A5: Restricted categories policy: which categories are restricted or
  banned per country, and what extra checks they need (for example
  licences for financial services).
- OQ-A6: Charge by delivered impressions (CPM) instead of spreading the
  budget over flight time, once pacing exists?
