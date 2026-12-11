# ADR 0017: Help desk (customer support tickets)

- Status: Accepted 2026-12-09 (build team, under the product owner's
  standing instruction to decide technical questions)
- Related: design board "Ops portals" screen O1 Support desk, Gate A Q5
  (support desk becomes the help desk portal), ADR 0008 (audit log), ADR
  0013 (events and notifications)

## Context

Gate A placed the design's Support desk in its own help desk portal. There
was no way for a customer to reach support, and no ticket store.

## Decision

- **New module `helpdesk`** (schema `helpdesk`): tickets (number from
  10001, subject, category, channel, priority, status new/open/pending/
  solved, assignee, first-response and solve times, due time), messages
  (customer, agent or internal note), and macros (canned replies, seeded).
- **Customer API** (any signed-in user): `POST/GET /support/tickets`,
  `GET /support/tickets/{id}`, `POST /support/tickets/{id}/messages`. A
  customer sees only their own tickets (another user's is 404) and never
  sees internal notes or agent IDs ("Loop Support"). Limits: 10 unsolved
  tickets per customer, 200 messages per ticket, 5000 characters a message.
- **Agent API** (new realm role `support`, step-up MFA, checked in the
  service layer): queue views (`mine`, `unassigned`, `pending`, `solved`)
  ordered by due time, tab counts, ticket with notes, the customer's
  previous tickets, macros, `PATCH` for assign (to yourself or nobody),
  priority (Escalate = urgent) and status, and replies or notes. Changes
  are audited (`ticket.updated`); a public reply emits `ticket.replied`,
  which the notifications consumer turns into a `support_reply`
  notification (new `ticket_id` field).
- **First-response targets by priority:** urgent 1 h, high 4 h, normal
  24 h, low 72 h. Safety tickets start at high, the rest at normal. Before
  the first answer the due time follows the priority; a customer reply to
  a waiting or solved ticket reopens it and restarts the clock.
- **Help desk portal** (`frontend/apps/helpdesk-portal`, port 3003,
  Keycloak client `helpdesk-portal`): queue, conversation with notes and
  macros, Priority / Assign / Escalate, "Send & pending" and "Send & solve",
  and the customer's profile and previous tickets. The dev `staff` user has
  the `support` role.
- **Mobile app:** Settings > Support > Contact support (my requests, new
  request, conversation); support replies appear in Activity.

## Consequences

- Customers and agents can hold a conversation end to end; agents' actions
  are on the audit trail.
- Parts of the design are not shown until their services exist: the
  customer's coin balance, spend, refunds, chargebacks and transactions
  (needs an agent-facing payments view), attachments, translation, global
  search (ticket, user, order, email), agent availability, and assigning to
  another agent (needs an agent directory).

## Open questions

- OQ-D1: Are the first-response targets (1 h / 4 h / 24 h / 72 h) right,
  and should there be a resolution target too?
- OQ-D2: Should agents see a customer's coin and payout history in the
  desk? It needs a read-only payments view and a decision on which roles
  may see financial data.
- OQ-D3: Assignment between agents and teams (skills, round robin) and
  agent availability: which rules apply?
- OQ-D4 (decision 8: support by email in phase 2; the relay exists since ADR 0030): Email and web-form channels: is support by email in scope, and
  from which address?
