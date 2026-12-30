# ADR 0064: Profile photo and changing the username

- Status: Accepted
- Date: 2026-12-22
- Builds on: ADR 0037 (product photos), ADR 0041 (profile extras)
- Asked for by Sol on 22 Dec 2026 ("finish all remaining things")

## Decision

1. **Photo**: `PUT /users/me/photo` takes one JPEG or PNG (5 MB, 4096
   pixels a side). core-api keeps the middle square at up to 512 pixels
   and encodes it again, so location and other metadata, and anything
   hidden in the file, are gone. Files are public under
   `media/profiles/<user>/<photo>.jpg`; a new photo has a new address and
   the old file is deleted. Without a photo, initials show as before.
2. **Moderators can take a photo down** from the account's page in the
   admin portal, with a reason, step-up MFA and an audit entry. People
   report a photo by reporting the account.
3. **Username**: `PATCH /users/me` with `handle`, 3 to 30 of a-z, 0-9,
   dot and underscore, screened like a caption. It can change once every
   30 days. The old one stays reserved for its owner for 30 days, so
   nobody can pose as them. A few official-looking names are refused.
4. **Signing in does not change.** Keycloak keeps the name chosen at
   sign-up, so people log in with that name, their email or their phone.
5. Search now also hears about a changed name or username.

## Consequences

- The media bucket needs `media/profiles/*` readable by everyone and
  writable by core-api. The dev stack and the Ceph script do this;
  installations that manage policies by hand must add it.
- The gateway and the ingress now let bodies of up to 6 MB through, for
  photos. Shop photos over 1 MB were refused there before, by mistake.
  core-api limits every other body itself.
- Old @mentions of a changed username stay as text and find nobody.

## Open questions

- OQ-PP1: profile photos are not checked against the child-safety hash
  list (ADR 0054), which only the media worker reads. Before a public
  launch, they should go through it.
