# ADR 0066: Closing an account and downloading your data

- Status: Accepted
- Date: 2026-12-22
- Builds on: ADR 0013 (retention), ADR 0054 (child safety), ADR 0062 (deleted videos)
- Asked for by Sol on 22 Dec 2026 ("finish all remaining things")

## Decision

1. **Deactivate** hides the account until its owner comes back. **Delete**
   hides it the same way and erases it after 30 days. Until then, signing in
   offers "Keep my account", which brings everything back.
2. **While closed**, other people get 404 for the profile and videos, and
   the account's comments, search results and list entries are left out.
   Nobody can message it, and its Shop products are off sale. Moderators
   still see it. The owner's own calls answer 403 `account-closed`, except
   for reading the account, its data download, support, and the way back.
3. **Refused** while the person is LIVE, has open Shop orders (bought or
   sold), or has a staff role. Suspended and banned people may delete their
   account and download their data too.
4. **Erasing** runs hourly in core-api. Each module deletes its own tables
   in one transaction, then the profile photo and the Keycloak account go.
   A failure is tried again an hour later. It is written to the audit log.
5. **Your data** is one JSON file, made on request: account, posts,
   activity, messages, LIVE, watch history, coins, orders, support, safety.

## What is erased and what stays

| Erased | Kept, and why |
|---|---|
| Video files, captions, playlists | Empty video rows: other people's comments and Duets point at them |
| Comments (with their replies), likes, saves, follows, blocks | |
| Messages the person sent | What others sent them, for those others |
| Settings, family links, notifications, watch history, support tickets | |
| Name, username, bio, photo, sign-in account | The user id, shown as "Deleted account" |
| Buyer's address, cart, shop name | Orders, coins, payouts, ads: financial records |
| Free text in reports | Reports, strikes, appeals and the audit log: safety and proof |

A child-safety case that is open or was reported holds the erasure until the
case is dismissed, because the data is evidence. An open order holds it too.
Both are looked at again every day.

## Consequences

- Every request does one more primary-key lookup, for the closure.
- A username is free again once the account is erased.
- Unused coins and earnings not paid out are lost. The page says so.
- Backups still hold erased data until they expire.

## Open questions

- OQ-CA1: whether 30 days, and keeping financial records without a name, fit
  the law in Ethiopia needs a lawyer's answer.
- OQ-CA2: how long a reported child-safety case must hold the data.
