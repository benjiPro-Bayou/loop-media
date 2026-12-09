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

Until the help desk portal screen lands, use Swagger UI at `/docs`:

1. `GET /v1/moderation/reports` lists open reports, oldest first. Use
   `status=action_taken` or `status=no_violation` to review past decisions.
2. Check the target (`GET /v1/videos/{id}` or `GET /v1/users/{id}`).
3. `POST /v1/moderation/reports/{id}/decision` with
   `{"status": "action_taken" | "no_violation", "note": "..."}`. The note is
   kept with the report and in the audit log.

`action_taken` on a video removes it for everyone except its creator.
For users and comments, take the action in Keycloak or the database by
runbook until suspension and comment removal APIs exist (ADR 0012).

A decision is final. Sending the same decision again is harmless; sending
a different one returns 409.
