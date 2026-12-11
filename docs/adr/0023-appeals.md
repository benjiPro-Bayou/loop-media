# ADR 0023: Appeals and trust and safety notifications

- Status: Accepted 2026-12-10 (build team, under the product owner's
  standing instruction to decide technical questions)
- Related: ADR 0012 (reports and moderation), ADR 0013 (notifications),
  ADR 0022 (account enforcement), design screen Admin 04 Appeals

## Context

ADR 0022 let moderators remove videos and restrict, suspend or ban
accounts. Creators only saw a 403 message and had no way to ask for a
second look (OQ-U1). The admin design has an Appeals screen (04): a queue,
the appellant's statement next to the original decision, and Overturn /
Uphold / Escalate.

## Decision

- **Removals are recorded.** `moderation.video_removals` keeps one row per
  removed video: creator, reason, moderator and time. It is written when a
  report decision or a take-down removes the video, and deleted when the
  video is restored.
- **Appeals live in the `moderation` schema** (`moderation.appeals`).
  - A creator can appeal a removal of their own video, or the
    restriction, suspension or ban on their account.
  - The statement is 1 to 1,000 characters.
  - The appeal copies the original action, reason and moderator.
  - Only one appeal per target can be open. Filing again returns the open
    one (200).
  - Each decision can be appealed once: after an appeal is upheld or
    overturned, the same removal or action is refused (422). A new
    removal or action can be appealed again.
  - Suspended and banned accounts can call `GET /v1/account/status` and
    `POST /v1/appeals`; ADR 0022's standing middleware allows both.
- **Second review is enforced in the service.**
  - The moderator who took the original action cannot decide the appeal
    (422), and nobody can decide their own appeal.
  - Overturn restores the video, or reinstates the account (an audited
    `account.reinstate`).
  - Uphold keeps the decision.
  - Escalate keeps the appeal open on the escalated tab.
  - Every decision needs a note, which the creator sees. Upheld and
    overturned are final: the same decision again is harmless, and a
    different one returns 409.
  - Decisions are audited as `appeal.<outcome>`.
- **Creators are told.** Three new notification kinds, written through the
  outbox:
  - `account_action` (restrict, suspend, ban, reinstate, strike);
  - `video_removed` (with the policy reason);
  - `appeal_decided` (upheld or overturned).
- **Staff APIs.** Each needs the moderator role and step-up MFA:
  `GET /v1/moderation/appeals` (by status, or `mine`),
  `GET /v1/moderation/appeals/stats`, `GET /v1/moderation/appeals/{id}`
  and `POST /v1/moderation/appeals/{id}/decision`.
- **Screens.** The admin portal has Appeals (04) in the Manage section.
  The mobile app has Settings > Account status, with an appeal form, and
  the new Activity rows open it.

## Consequences

- OQ-U1 is answered for in-app notifications.
- Covered by integration tests `TestVideoAppealOverturned` and
  `TestAccountAppealWhileSuspended`, the security matrix, the contract
  tests and the admin e2e `appeals.spec.ts`.
- Escalated appeals use the same moderator role. There is no separate
  senior role yet (OQ-AP2).
- Strikes cannot be appealed on their own. They are part of the account
  record shown to the reviewer.
- The web client has no account status screen yet; web users see the 403
  message and can appeal from the phone app.

## Open questions

- OQ-AP1: Is there a time limit for filing an appeal (for example 180
  days after the decision)? None is enforced now.
- OQ-AP2: Who handles escalations: a policy team role, with its own queue
  and permissions?
- OQ-AP3: Should an overturn also remove a strike given for the same
  violation, and should "age-restrict instead" be an outcome?
- OQ-AP4 (answered 2026-12-11 by ADR 0030: yes, through the company SMTP relay): Should creators also be told by email (for banned accounts that
  can no longer open the app)? Which email provider?
- OQ-AP5: Review targets for appeals (for example 24 hours) and an
  overdue indicator, as the reports queue has.
