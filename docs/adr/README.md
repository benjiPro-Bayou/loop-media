# Architecture decision records

One record per decision. The decisions log in the project pack (section 3)
lists the same decisions by D-number; this table links the two.

| ADR | Title | Status | Decisions log |
| --- | --- | --- | --- |
| [0001](0001-gate-a-scope-decisions.md) | First-release scope and architecture choices (Gate A) | Accepted | D-04 (NGINX ingress), D-05 (ClickHouse deferred), D-06 (modular monolith first) |
| [0002](0002-openapi-31-with-oapi-codegen.md) | OpenAPI 3.1 source with a generated 3.0 build for code generation | Accepted | D-08 |
| [0003](0003-payments-in-process-until-grpc.md) | Payments run inside core-api until the gRPC split | Accepted | (Gate C) |
| [0004](0004-rate-limits-and-cors.md) | Per-user rate limits in Redis, CORS allowlist per portal | Accepted | D-07 |
| [0005](0005-api-docs-and-contract-tests.md) | Staff-only API docs, house Spectral rules, Schemathesis in CI | Accepted | (Gate E) |
| [0006](0006-development-stack.md) | Development stack in Docker Compose, secrets from Vault | Accepted | (Gate F); open questions OQ-F1, OQ-F2 |
| [0007](0007-frontends.md) | Frontends on one generated client, screens the API supports | Accepted | D-09 |
| [0008](0008-security-sprint.md) | Token rotation, CI security gates and the audit log | Accepted | (Gate H); open questions OQ-H1 to OQ-H3 |
| [0009](0009-nats-jetstream-event-bus.md) | NATS JetStream as the event bus, fed by a transactional outbox | Accepted | D-01 |
| [0010](0010-social-graph-in-postgresql-and-redis.md) | Social graph in PostgreSQL and Redis, not Neo4j | Accepted | D-02 |
| [0011](0011-live-streaming-server.md) | Live streaming server (OvenMediaEngine, pending evaluation) | Open | D-03 |
| [0012](0012-reports-moderation-and-engagement.md) | Reports, moderation and engagement (follows, blocks, likes, saves) | Accepted | |
| [0013](0013-outbox-relay-notifications-messages.md) | Outbox relay, in-app notifications and direct messages | Accepted | |
| [0014](0014-search-on-opensearch.md) | Search on OpenSearch, fed by the outbox | Accepted | |
| [0015](0015-media-pipeline.md) | Media pipeline (scan, transcode, publish) | Accepted | |
| [0016](0016-admin-trust-and-safety.md) | Admin portal Trust & Safety and audit trail | Accepted | |
| [0017](0017-help-desk.md) | Help desk (customer support tickets) | Accepted | |
| [0018](0018-finance-ledger-views.md) | Finance portal ledger views | Accepted | |
| [0019](0019-ads-operations.md) | Ads operations (business portal) | Accepted | |
| [0020](0020-live-streaming.md) | Live streaming, phase 1 | Accepted | |
| [0021](0021-creator-analytics.md) | Creator analytics, phase 1 | Accepted | |
| [0022](0022-account-enforcement-and-content-admin.md) | Account enforcement, user directory and content admin | Accepted | |
| [0023](0023-appeals.md) | Appeals and trust and safety notifications | Accepted | |
| [0024](0024-rules-and-filters.md) | Automated rules and filters | Accepted | |
| [0025](0025-logs.md) | Log search for administrators | Accepted | |
| [0026](0026-roles-and-access.md) | Staff roles and access for administrators | Accepted | |
| [0027](0027-dead-letters.md) | Dead letters and replay | Accepted | |
| [0028](0028-tracing.md) | Distributed tracing | Accepted | |
| [0029](0029-alert-routing.md) | Alert routing to the on-call email | Accepted | |
| [0030](0030-email-notices.md) | Email notices through an SMTP relay | Accepted | |
| [0031](0031-push-notifications.md) | Push notifications through Firebase Cloud Messaging | Accepted | |
| [0032](0032-live-event-stream.md) | Live events over Server-Sent Events | Accepted | OQ-RT1, OQ-RT2 |
| [0033](0033-release-1-decisions.md) | Release 1 decisions on money, partners, legal and people | Accepted | |
| [0034](0034-coins.md) | Coins: price list, wallets and purchases (release 2) | Accepted | |
| [0035](0035-live-gifts.md) | LIVE gifts and creator earnings | Accepted | |
| [0036](0036-coin-refunds.md) | Coin refunds, chargebacks and new-account limits | Accepted | OQ-C3 |
| [0037](0037-shop-catalogue.md) | Shop sellers and catalogue | Accepted | OQ-SH1 |
| [0038](0038-shop-orders.md) | Shop cart, checkout, orders and returns | Accepted | OQ-SH2, OQ-SH3 |
| [0039](0039-camera-looks.md) | Live camera filters, beauty and effects | Accepted | OQ-CL1, OQ-CL2 |
| [0040](0040-phone-publishing.md) | Go LIVE from the phone (LIVE phase 2) | Accepted | OQ-P1, OQ-P2, OQ-P3 |
| [0041](0041-discover-sounds-profiles.md) | Discover trends, sounds, LIVE search and profile extras | Accepted | OQ-SN1, OQ-SN2 |
| [0042](0042-settings-family-mentions.md) | Settings on the server, screen time, family pairing and mentions | Accepted | OQ-ST1, OQ-ST2 |
| [0043](0043-admin-health-helpdesk-coins.md) | Incidents and system health on the admin Overview; coins in the help desk | Accepted | OQ-HL1 |
| [0044](0044-advertiser-self-service.md) | Advertiser self-service sign-in | Accepted | OQ-AS1 |
| [0045](0045-post-options.md) | Post options: cover, location, audience, comments, schedule | Accepted | OQ-PO1, OQ-PO2 |
| [0046](0046-edits-photo-text-posts.md) | Edit tools, camera speed, photo and text posts | Accepted | OQ-ED1, OQ-ED2 |
| [0047](0047-duet-stitch.md) | Joining Duet and Stitch videos | Accepted | OQ-RX1, OQ-RX2 |
| [0048](0048-live-reconnect-abr.md) | LIVE reconnect grace and adaptive bitrate | Accepted | |
| [0049](0049-iphone-live.md) | Go LIVE from the iPhone camera | Accepted | OQ-IL1, OQ-IL2 |
| [0050](0050-animated-ar-effects.md) | Animated effects and AR masks | Accepted | OQ-AR1, OQ-AR2 |
| [0051](0051-real-payments.md) | Real payments: Chapa and Google Play | Accepted | OQ-PAY1, OQ-PAY2, OQ-PAY3 |
| [0052](0052-phone-signup.md) | Phone sign-up by SMS code | Accepted | OQ-PH1, OQ-PH2 |
| [0053](0053-google-sign-in.md) | Continue with Google | Accepted | OQ-GO1 |
| [0054](0054-child-safety-hash-matching.md) | Child-safety hash matching and hotline cases | Accepted | OQ-CS1..OQ-CS4 |
| [0055](0055-production-platform-and-slos.md) | Production platform, staging first, and launch SLOs | Accepted | OQ-PL1..OQ-PL3 |
| [0056](0056-for-you-ranking.md) | For You ranking, with Amharic | Accepted | OQ-FY1..OQ-FY3 |
| [0057](0057-automated-moderation.md) | Automated moderation | Accepted | OQ-AM1..OQ-AM3 |
| [0058](0058-live-battles.md) | LIVE battles | Accepted | OQ-LB1..OQ-LB3 |
| [0059](0059-comment-tools.md) | Editing, deleting, replies, likes and pins on comments | Accepted | OQ-CM1, OQ-CM2 |
| [0060](0060-comment-gifts.md) | Gifts for comments | Accepted | OQ-CG1, OQ-CG2 |
| [0061](0061-passwords.md) | Changing and resetting passwords | Accepted | OQ-PW1 |
| [0062](0062-own-videos-and-lists.md) | Own videos, lists of videos and people, and blocking | Accepted | OQ-OV1 |
| [0063](0063-follow-requests.md) | Private accounts approve their followers | Accepted | OQ-FR1 |
| [0064](0064-profile-photo-and-username.md) | Profile photo and changing the username | Accepted | OQ-PP1 |
| [0065](0065-following-feed.md) | The Following feed | Accepted | none |
| [0066](0066-close-account-and-download-data.md) | Closing an account and downloading your data | Accepted | OQ-CA1, OQ-CA2 |
| [0067](0067-reposts-post-notifications-and-sharing.md) | Reposts, post notifications, sharing to a chat, help center | Accepted | None |

## How to add one

Copy the shape of an existing record: title, status, context, decision,
consequences, open questions. Number it next in sequence, add a row above,
and add or update the matching D-number in the project pack.
