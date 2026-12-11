# ADR 0022: Account enforcement, user directory and content admin

- Status: Accepted 2026-12-10 (build team, under the product owner's
  standing instruction to decide technical questions)
- Related: ADR 0012 (reports and moderation), ADR 0016 (admin portal Trust
  & Safety, audit trail), ADR 0008 (audit log), design screens Admin 07
  Users, 08 User detail and 09 Content

## Context

Moderators could remove a reported video. They could not act on an
account: restrict it, suspend it, ban it or record a strike. They also
could not find a user or a video unless someone had reported it. ADR 0012
left account actions to a runbook in Keycloak or the database. The admin
design has three screens for this:

- 07 Users: search, filters by standing, a table with risk and region.
- 08 User detail: profile, counts, enforcement history, logins and devices,
  linked accounts, payments, PII reveal, and Restrict / Suspend / Ban /
  Force reset / Revoke sessions.
- 09 Content: a video table with ML labels and distribution, plus tabs for
  comments, sounds, hashtags, LIVE replays and featured items.

## Decision

- **Account standing lives in the `moderation` schema.**
  - `account_actions` keeps every action: restrict, suspend, ban,
    reinstate or strike, with a reason, a note, an optional end time and
    the moderator who took it.
  - `account_standing` holds the one standing in force, if any.
  - Restrictions and suspensions can end on their own after 1 to 365 days.
  - Bans and strikes have no end time. A strike counts for 90 days.
  - Strike policy (OQ-U2 default, migration moderation 00006): three
    unvoided strikes in 90 days suspend the account for 7 days in the
    same transaction as the third strike, audited with `auto: true`; a
    ban or a longer suspension is left alone. A video removal (from a
    report or the content list) gives the creator a strike for Minor
    safety, Violence or dangerous acts and Hate speech; on the content
    list the moderator can override that with `strike`. The removal keeps
    its strike's ID, and restoring the video (by hand or by an overturned
    appeal) sets the strike's `voided_at`, so it stops counting.
  - Reinstate clears the standing.
  - Each action is written to the audit log as `account.<action>`, in the
    same transaction.
  - Moderators cannot act on their own account.
- **Enforcement happens in core-api, not at the gateway or in Keycloak.**
  - After authentication, `authz.StandingMiddleware` looks up the caller's
    standing. Each instance caches the answer for 15 seconds, and an action
    clears the cache at once on the instance that took it.
  - A suspended or banned account is refused (403
    `problems/account-standing`) everywhere except reading its own account
    and its support tickets, so it can still contact support.
  - A restricted account can still watch and read. The services that post
    refuse it: uploads, comments, direct messages and going LIVE each call
    `authz.RequireNotRestricted`. This puts the check in the service layer,
    as the brief requires.
  - Tokens are not revoked. A suspended account's token stays valid at
    Keycloak until it expires, but every call it makes is refused.
- **Staff APIs.** Each needs the moderator role and step-up MFA, checked
  in the services.
  - `GET /v1/admin/users`: search by user ID, or by part of a handle or
    display name, or filter by standing.
  - `GET /v1/admin/users/standing-counts`.
  - `GET /v1/admin/users/{id}`: profile, followers and following, video
    counts, reports on the account, strikes, standing and history.
  - `POST /v1/admin/users/{id}/actions`: takes an Idempotency-Key.
  - `GET /v1/admin/videos`: videos in any state, searchable by ID or
    caption, filterable by state or creator, with views kept for 90 days
    and the report count.
  - `PUT /v1/admin/videos/{id}/removal` and
    `POST /v1/admin/videos/{id}/restoration`: both take a reason and are
    audited as `video.removed` or `video.restored`.
  - Restore only works on a video that finished processing. It writes
    `video.published` again, so search picks the video up.
- **Admin portal.** A new "Manage" section, shown to moderators, holds
  Users (07), User detail (08, with Overview, Content and Reports tabs and
  the action forms) and Content (09, the Videos tab with a review panel
  that plays the video).

## Consequences

- Moderators can find any account or video and act on it, with an audit
  trail. The runbook in ADR 0012 is no longer needed for suspensions.
- Covered by:
  - integration tests `TestAccountEnforcement` and `TestAdminContentList`;
  - the security matrix;
  - the unit test `TestStandingMiddleware`;
  - admin e2e `users-content.spec.ts` (restrict, refused upload,
    reinstate, take down, restore);
  - responsive and axe checks.
- The audit row for a take-down or restore is written after the content
  change, in a separate transaction, because content owns its schema.
  Both steps are idempotent, so if the audit write fails, the moderator
  retries.
- Left out of the screens rather than shown as fake:
  - risk score;
  - region, verified, under-18 and follower filters;
  - export;
  - logins and devices, linked accounts, payments and PII reveal;
  - Message, Force reset and Revoke sessions;
  - ML labels and distribution;
  - the Comments, Sounds, Hashtags, LIVE replays and Featured tabs;
  - bulk actions.
- The directory search uses `ILIKE` on PostgreSQL. This is fine at
  development scale; at production scale it needs an index or OpenSearch
  (OQ-U3).

## Open questions

- OQ-U1 (answered: in-app notices, ADR 0023, and email, ADR 0030): Should users be told about an action by notification or email,
  with the policy and an appeal link? For now they see only the 403
  message. Appeals are the next admin screen (04).
- OQ-U2: Strike policy. Default applied (2026-12-11, open decisions doc):
  90 days, 3 strikes suspend for 7 days, removals for the three gravest
  reasons strike by default, a restore voids the strike. Policy can still
  change the numbers (constants in internal/moderation/accounts.go) or the
  reason list.
- OQ-U3: Staff directory search at scale: search by email or phone (those
  are in Keycloak, not core-api), and the trigram index or OpenSearch index
  this needs.
- OQ-U4: Identity actions. Force password reset, revoke sessions, the
  logins and devices list and PII reveal all need the Keycloak admin API.
  Which service account does that, with what scope and what audit?
- OQ-U5: Content tabs beyond videos (comments, sounds, hashtags, replays,
  featured items) and ML labels: in which phase, and from which
  classifier?
- OQ-U6: Can a moderator act on another staff member's account, or does
  that need an admin?
