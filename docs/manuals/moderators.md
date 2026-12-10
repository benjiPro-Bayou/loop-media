# Moderator manual

Audience: trust and safety staff. Needs the `moderator` role and an OTP
app; decisions need a sign-in with OTP in the last 5 minutes.

On the development stack the `staff` user has the role.

## What reaches you

Users report a video, a user or a comment from the app. Each report has a
reason, an optional sub-reason, a note of up to 300 characters and, for a
video, the moment it starts. A user can have only one open report per
target; reporting again returns the open one.

## Working the queue

Use the admin portal (http://localhost:3001 on the development stack;
ADR 0016):

1. **Overview** shows open reports, reports past the 4-hour review target,
   the last 24 hours and open reports by reason.
2. **Abuse reports** lists the queue, oldest first; filter by status to
   review past decisions.
3. **Case review** plays the reported video from the reported moment,
   shows the account, every report on the same target and the history.
   Choose **Take action** or **No violation**, add a note, and submit. The
   note is kept with the report and in the audit log. Prev and Next walk
   the open queue.

4. **LIVE monitor** shows every stream that is LIVE now, with viewers and
   time on air. **Watch** plays it in the tile (muted). **End** asks for a
   reason, ends the stream for everyone, drops the creator's encoder and
   refuses its key; it is recorded in the audit log as `live.stopped`. The
   side panel counts streams LIVE now and ended by moderators in the last
   hour, and lists the latest stops (ADR 0020).

The same calls are in Swagger UI at `/docs` (`/v1/moderation/...`).

`action_taken` on a video removes it for everyone except its creator.
For users and comments, take the action in Keycloak or the database by
runbook until suspension and comment removal APIs exist (ADR 0012).

A decision is final. Sending the same decision again is harmless; sending
a different one returns 409.
