# Finance portal: payouts

http://localhost:3002 on the development stack. For users with the
`finance` role.

## Sign in

Sign in with your username, password and a one-time code from your
authenticator app. The first time, the portal asks you to scan a QR code to
enrol the app. Users without the `finance` role cannot use the portal.

Money actions need a recent code. If you signed in with your code more
than 5 minutes ago, a request or approval is refused with a message about
the authenticator app: sign out, sign in again with a new code, and retry.

## Request a payout

1. Under **Request a payout**, enter the **Payee** (the creator's user ID),
   the **Amount** and currency, and a **Reference** (up to 140 characters,
   for example "Weekly creator payout").
2. Select **Request**.
3. The payout appears in the list as **Awaiting approval**. The amount is
   moved out of the payee's balance into "payouts in transit" in the ledger
   at once, so the same money cannot be requested twice.

A request fails if the payee's balance does not cover the amount. Sending
the same request twice (for example after a network error) does not
create a second payout.

## Approve a payout

Payouts need a second finance user (maker-checker).

1. Find the payout in the list and select **Approve**, or enter its ID
   under **Approve a payout by ID** and select **Approve payout**.
2. You cannot approve a payout you requested; the portal marks such payouts.
3. Approved payouts show **Approved to send**.

Sending approved payouts to a bank is not built yet (bank connectors are in
a later phase). Every request and approval is written to the audit log with
your user ID.

## Problems

| What you see | What to do |
| --- | --- |
| "Insufficient balance" | Check the amount; the payee is owed less |
| "You requested this payout, so another finance user must approve it." | Ask another finance user to approve |
| "The payout is not awaiting approval" | It was already approved; refresh the list |
| "... Payouts need the finance role and a sign-in with your authenticator app." | Your code is older than 5 minutes, or you lack the role: sign in again with a new code; if it persists, ask an administrator for the `finance` role |
