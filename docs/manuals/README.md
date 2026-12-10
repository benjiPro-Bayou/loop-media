# User and admin manuals

Audience: support and operations. One manual per portal that exists today.

| Who | Manual | Status |
| --- | --- | --- |
| Creators and viewers (web and mobile) | [creators.md](creators.md) | Feed, video page with comments, upload |
| Finance staff | [finance.md](finance.md) | Payout requests and approvals |
| Administrators | [admin.md](admin.md) | Connectors; the audit trail is in the admin portal (ADR 0016) |
| Testers | [testers.md](testers.md) | Test APK of the mobile app, sample data, phone and tablet checks |
| Moderators | [moderators.md](moderators.md) | Trust & Safety in the admin portal: overview, abuse reports, case review |
| Support agents | [helpdesk.md](helpdesk.md) | Help desk portal: ticket queue, replies, notes, macros |
| Ads operations | [ads.md](ads.md) | Business portal: creative review, advertisers and KYB, campaigns |

Every screen shows errors in plain words. When something fails, the
response carries a request ID (`X-Request-ID`); ask the user for the time
and what they were doing, and find the request in core-api's logs by that
ID.
