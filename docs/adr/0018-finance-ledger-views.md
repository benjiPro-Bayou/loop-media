# ADR 0018: Finance portal ledger views

- Status: Accepted 2026-12-09 (build team, under the product owner's
  standing instruction to decide technical questions)
- Related: design board "Ops portals" screens F1 to F7, Gate A Q4 (finance
  = payouts, reconciliation, coins and gifts ledger; card collection,
  chargebacks, FX and tax are open questions), ADR 0003 (ledger)

## Context

The finance portal could request and approve payouts, but had no list:
the table only showed payouts handled in the browser session. The design's
F screens describe a full treasury desk (bank balances, settlement runs,
bank reconciliation, payees with KYC and tax forms, disputes, coins, tax
and close).

## Decision

Build the parts the ledger can answer today, all read-only, finance role
and step-up MFA, checked in the payments service:

- `GET /payouts` (newest first, by status or payee).
- `GET /finance/overview`: per currency, payee liability and payee count,
  payouts in transit, waiting for a checker, approved in 30 days (F1).
- `GET /finance/payees`: available balance, payouts waiting for a
  checker and last payout per payee account (F4).
- `GET /finance/journal`: journal entries with their signed postings,
  optionally for one business object (the ledger side of F3).
- Portal pages Overview, Payouts (now listing real payouts, with the
  approvals panel showing every payout waiting for a checker), Payees and
  Ledger journal. Indexes for these lists (payments migration 00002).

## Consequences

- Finance can see what is owed, what waits for approval and every ledger
  movement without database access.
- Not built, because the services or decisions do not exist yet: bank
  balances and money flow (bank connectors), settlement runs and NACHA or
  SEPA files (F2), statement matching (F3 bank side), KYC, tax forms,
  holds and payout methods (F4), disputes and refunds (F5, card
  collection is an open question), coins and gifts (F6, needs the coins
  service), tax filings and period close (F7).

## Open questions

- OQ-L1: Settlement runs: batch payouts by country and rail with two
  approvers over a threshold (the design says over $5M)? Which banks and
  file formats first?
- OQ-L2: Bank statement feed for reconciliation: which banks, which format
  (camt.053, BAI2, MT940), and how often?
- OQ-L3: Coins and gifts: price tiers, store fees, creator share (design
  says 50% after store fees) and breakage policy need product and finance
  sign-off before the coins service is built.
