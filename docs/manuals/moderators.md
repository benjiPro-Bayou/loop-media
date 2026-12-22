# Moderator manual

Audience: trust and safety staff. Needs the `moderator` role and an OTP
app; decisions need a sign-in with OTP in the last 5 minutes.

On the development stack the `staff` user has the role.

## What reaches you

Users report a video, a user or a comment from the app. Each report has a
reason, an optional sub-reason, a note of up to 300 characters and, for a
video, the moment it starts. A user can have only one open report per
target; reporting again returns the open one.

Loop also files reports itself: **Automated rule** (a caption, comment or
message matched a review rule) and **New account review** (one of the
first 3 videos of an account under a day old, held before publishing).
For a held video, **No violation** publishes it and **Action taken**
removes it; until then only you and the creator can see it.

## Working the queue

Use the admin portal (http://localhost:3001 on the development stack;
ADR 0016):

1. **Overview** shows open reports, reports past the 4-hour review target,
   the last 24 hours and open reports by reason.
2. **Abuse reports** lists the queue, oldest first; filter by status to
   review past decisions.
3. **Case review** plays the reported video from the reported moment,
   shows the account, every report on the same target and the history.
   For a comment it shows the text and what it said before each edit, even
   if its author has deleted it (for 30 days); taking action removes the
   comment and its replies.
   Choose **Take action** or **No violation**, add a note, and submit. The
   note is kept with the report and in the audit log. Prev and Next walk
   the open queue.

4. **LIVE monitor** shows every stream that is LIVE now, with viewers and
   time on air. **Watch** plays it in the tile (muted). **End** asks for a
   reason, ends the stream for everyone, drops the creator's encoder and
   refuses its key; it is recorded in the audit log as `live.stopped`. The
   side panel counts streams LIVE now and ended by moderators in the last
   hour, and lists the latest stops (ADR 0020).

5. **Users** finds any account by handle, name or user ID, or lists the
   restricted, suspended or banned ones. Open an account to see its
   counts, standing, strikes, enforcement history, videos and the reports
   on it, and to act on it:
   - **Restrict**: no uploads, comments, messages or LIVE; watching still
     works. Pick a length or "Until reinstated".
   - **Suspend**: nothing works except reading the account and contacting
     support. Pick a length or "Until reinstated".
   - **Ban account**: a suspension with no end.
   - **Strike**: recorded on the account; strikes count for 90 days.
     Three strikes in 90 days suspend the account for 7 days on their own
     (reason "Automatic: 3 strikes in 90 days"), unless it is already
     banned or suspended for longer.
   - **Reinstate**: lifts the restriction, suspension or ban now.
   Every action needs a reason, takes effect within seconds and is in the
   audit log as `account.<action>` (ADR 0022).
6. **Content** lists every video in any state, newest first, with
   creator, views in the last 90 days and reports. Search by video ID or
   caption, or filter by status. **Review** plays the video; **Take down**
   removes it with a reason, and **Restore video** puts a removed one back.
   Both are in the audit log. **Add a strike to the creator** is ticked
   for Minor safety, Violence or dangerous acts and Hate speech; untick it
   or tick it for another reason as the case needs. Removing a video from
   a report gives a strike for those three reasons only. Restoring a video
   voids the strike it gave (shown as voided in the history), including
   when an appeal is overturned.
7. **Appeals** lists creators' appeals of a removed video or an account
   action, with tabs for pending, escalated, upheld, overturned and the
   ones you decided. Open one to see the statement, the original reason,
   the video or the account's standing, strikes and earlier appeals. You
   cannot decide an appeal of your own action: a second moderator does.
   Each decision needs a note, which the creator sees:
   - **Overturn** restores the video, or reinstates the account.
   - **Uphold** keeps the decision. The creator cannot appeal it again.
   - **Escalate** keeps it open on the escalated tab for a senior
     moderator.
   Decisions are in the audit log as `appeal.overturned` or
   `appeal.upheld` (ADR 0023).
8. **Rules & filters** screens captions, comments and direct messages
   before they are saved (ADR 0024):
   - **Keyword lists** hold terms, one per line. Matching ignores case and
     extra spaces; `*` stands for up to 40 characters.
   - **Blocked domains** lists link domains; a domain also covers its
     subdomains.
   - **Automated rules** connect a keyword list, or links to blocked
     domains, to captions, comments and/or messages, with an action:
     **Block** refuses the text, **Send to review** posts it and adds a
     report from "Automated rule" to Abuse reports. The switch turns a
     rule on or off; changes take effect within 15 seconds.
   - **Hits 24h** counts matches; **FP rate** is the share of the rule's
     review reports (last 30 days) you decided as no violation. Tune or
     turn off rules with a high rate.
   - **Test a rule** runs sample text through the rules that are on,
     without saving anything.

The same calls are in Swagger UI at `/docs` (`/v1/moderation/...`,
`/v1/admin/users...`, `/v1/admin/videos...`, `/v1/moderation/appeals...`, `/v1/moderation/rules...`).

`action_taken` on a video report removes the video for everyone except its
creator. Comment removal is not available yet.

A decision is final. Sending the same decision again is harmless; sending
a different one returns 409.

## Shop review

**Shop review** (under Manage) has two tabs:

- **Products in review**: every product, before it goes on sale. Check the
  photos, title, price and description. **Approve** puts it on sale;
  **Reject** needs a reason (photo, description, prohibited item,
  counterfeit, misleading price, other), which the seller sees.
- **Sellers**: applications to sell, and approved or suspended sellers.
  **Approve** a pending application; **Reject** or **Suspend** needs a
  note for the seller. Suspending takes all their products off sale.

Every decision needs step-up MFA and is in the audit trail.
