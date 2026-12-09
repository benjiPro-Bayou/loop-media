# User and admin manuals

Audience: support and operations. One manual per portal that exists today.

| Who | Manual | Status |
| --- | --- | --- |
| Creators and viewers (web and mobile) | [creators.md](creators.md) | Feed, video page with comments, upload |
| Finance staff | [finance.md](finance.md) | Payout requests and approvals |
| Administrators | [admin.md](admin.md) | Connectors |
| Testers | [testers.md](testers.md) | Test APK of the mobile app, sample data, phone and tablet checks |
| Moderators | [moderators.md](moderators.md) | Report queue and decisions through the API; the help desk portal screen follows (T-014) |
| Help desk | | Not built: help desk portal (T-014) |
| Business (ads) | | Not built: business portal (T-014) |

Every screen shows errors in plain words. When something fails, the
response carries a request ID (`X-Request-ID`); ask the user for the time
and what they were doing, and find the request in core-api's logs by that
ID.
