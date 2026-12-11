# ADR 0026: Staff roles and access for administrators

- Status: Accepted 2026-12-10 (build team, under the product owner's
  standing instruction to decide technical questions)
- Related: ADR 0004 (step-up MFA), ADR 0008 (audit log), ADR 0016 (admin
  portal), design screen Admin 13 Roles & access

## Context

Staff roles (`admin`, `moderator`, `support`, `finance`, `ads`, `staff`)
are Keycloak realm roles. They were assigned by hand in the Keycloak
console or by `infra/compose/keycloak/init.sh`, with no audit entry and no
second person for powerful roles. The admin design has a Roles & access
screen: a permission matrix of roles against permissions with member
counts, a staff list, access requests, SSO and session policy cards, a
"New role" button, "Invite staff", and a wellness safeguard for moderators
(grayscale and blur by default).

## Decision

- **Keycloak stays the source of truth** for who holds which role. core-api
  reads and changes realm-role mappings through Keycloak's Admin REST API
  with a dedicated confidential client, `core-api-directory`:
  - It has a service account and no browser or password flows.
  - Its service account holds only the `realm-management` roles
    `view-users`, `query-users`, `manage-users` and `view-realm`.
  - Its client secret comes from Vault (`secret/loop/keycloak-directory` in
    development; `vault.directoryPath` in the Helm chart).
  - Keycloak 26.8.2 admits Admin API tokens only when they carry the
    `kc-admin-api` scope, so the client has that scope as a default
    client scope (realm file and `init.sh`).
  - Without `LOOP_KEYCLOAK_ADMIN_URL` the endpoints answer 503.
- **New module `identity`** (schema `identity`), admin role and step-up MFA
  on every call, enforced in the service layer:
  - `GET /admin/roles`: the permission matrix. It is fixed in code and
    mirrors the role checks the services make, so it cannot drift into
    a promise the API does not keep.
  - `GET /admin/staff`: people holding at least one staff role
    (cursor-paged; at most 1,000 members are read per role).
  - `POST /admin/role-grants` (Idempotency-Key): by username. Moderator,
    support, ads and staff are granted at once. Admin and finance are
    sensitive: the grant becomes a row in `identity.access_requests`
    that a second administrator approves
    (`POST /admin/access-requests/{id}/decision`). The admin who asked
    and the person the role is for cannot approve. Rejecting needs no
    second person.
  - `POST /admin/role-removals`: removes the role and ends the user's
    Keycloak sessions, so refresh fails and the role is gone from new
    tokens at once (old access tokens expire within 10 minutes).
  - Nobody changes their own roles (422 `self-grant`), which also stops
    an administrator from removing their own admin role.
  - A new staff member without an OTP app gets Keycloak's
    `CONFIGURE_TOTP` required action, so they enrol at the next sign-in.
  - Every grant, request, rejection and removal is written to the audit
    log (`role.granted`, `role.requested`, `role.request_rejected`,
    `role.revoked`) in the same transaction as the Keycloak call's
    outcome: a failed Keycloak call leaves no audit row.
  - `GET /admin/security`: the realm's sign-in policy as Keycloak reports
    it (read-only), the step-up window and how many staff have no OTP app.
- **Wellness safeguard**: videos in the admin portal play in grayscale and
  stay blurred until hovered or focused. It is on by default and can be
  switched off per browser on the SSO & security tab.

## Consequences

- Role changes are audited and sensitive ones need two people, without a
  second copy of role data that could disagree with Keycloak.
- core-api now holds a credential that can change users in the realm. Its
  rights are limited to user management (no client or realm changes); a
  leaked secret is rotated in Vault and in Keycloak (security-guide.md, key and secret rotation).
- The Keycloak admin API is reached on the private network only
  (`keycloak:8080`, `keycloakInternalURL` in Kubernetes).

## Open questions

- OQ-RO1: Custom roles ("New role" in the design, for example Super admin
  or a Child Safety queue). Today roles and what they can do are fixed in
  code; custom roles need a permission model in the services first.
- OQ-RO2: SSO with a corporate identity provider (the design shows Okta
  SAML enforced for all staff) and hardware keys (WebAuthn) for admins.
  Keycloak supports both; which provider and when? Applied default
  (2026-12-11, open decisions doc): security keys now, for every staff
  role. Level 2 of the browser flow is two conditional subflows: "loop
  security key" (runs when the user has a WebAuthn credential) and "loop
  otp" (runs when no key was used, and starts OTP enrolment for staff
  without one). Either gives acr `mfa`, so step-up works the same. A user
  with a key must use it; an admin removes a lost key in Keycloak, after
  which OTP applies again. keycloak-init converges existing realms;
  `dev-reset-otp.sh` removes keys too. Corporate SSO waits until an
  identity provider exists.
- OQ-RO3: IP allow-list (corporate VPN) for staff portals, and the
  design's "re-auth for PII reveal".
- OQ-RO4: Time-limited grants (the design's audit sample shows a role
  that expires). Keycloak has no expiry on role mappings; it needs a
  scheduled job.
- OQ-RO5: Should the wellness safeguard be a server-side setting per
  moderator rather than per browser?
