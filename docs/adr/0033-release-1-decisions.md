# ADR 0033: Release 1 decisions on money, partners, legal and people

- Status: Accepted 2026-12-12 (Sol: "I accept the recommendations", for
  the twelve "Needs Sol" rows of the open decisions doc)
- Related: ADR 0019 (ads), ADR 0024 (rules and filters), ADR 0006 (MinIO,
  OQ-F1), ADR 0014 (search, OQ-S2), ADR 0008 (OQ-H3), ADR 0030, ADR 0032

## Decisions

| # | Question | Decision | Where it lands |
| --- | --- | --- | --- |
| 1 | Coins and gifts (Gate A Q4, OQ-L3, OQ-L5, OQ-AN5) | Release 2 (decided 2026-12-11). Launch with payouts only | Nothing built |
| 2 | Ads billing (OQ-A1) | Prepaid balance topped up by bank transfer; credit lines only for verified advertisers, the limit set by finance under maker-checker; ad spend posts to the ledger; no card collection, so PCI stays out of scope | ADR 0019, "Billing and categories" |
| 3 | Advertiser self-service (OQ-A4) | Ads ops onboards advertisers in release 1 (as built); self-service sign-in in release 2 | Business portal as is |
| 4 | Restricted ad categories (OQ-A5) | Banned: gambling, crypto, weapons, adult, tobacco and vaping. Checked: alcohol (18+, only where legal), financial services (licence number), health and pharmacy. Legal confirms the per-country list | ADR 0019, "Billing and categories" |
| 5 | CSAM and terrorist-content hash matching (OQ-RF1) | Blocker for a public launch: PhotoDNA Cloud, reporting to NCMEC or the national hotline, GIFCT later; legal owns the agreements | Deployment guide, "Before a public launch" |
| 6 | Object storage (OQ-F1) | MinIO from source for development and test; Ceph RGW in production (S3 API only, so configuration) | Helm `platform.s3Endpoint`, deployment guide |
| 7 | Push notifications (OQ-N1) | Superseded on 2026-12-11 by Loop's own event stream (ADR 0032); FCM code off by default | ADR 0031, ADR 0032 |
| 8 | Email provider | SMTP relay through the company mail service (built, ADR 0030) | ADR 0030 |
| 9 | Licences: OvenMediaEngine AGPL (OQ-L1), FFmpeg with libx264 GPL (OQ-M3) | Accepted while run unmodified and on-prem; legal confirms; revisit if images ship to third parties | Deployment guide, "Before a public launch" |
| 10 | Production search (OQ-S2) | Dedicated 3-node OpenSearch cluster; logs stay in Loki | Helm values, deployment guide |
| 11 | Registry until Harbor (OQ-H3) | Private GHCR until Harbor runs (as built) | CI as is |
| 12 | Owners | Split by role: platform lead (infra, backups), backend lead (API, ledger), frontend lead (apps, portals), security lead (secrets, audit). Names still to come | Close report, section 7 |

## Consequences

- Rows 2 and 4 change the ads module and the finance and business portals.
- Rows 5, 9 and the category list need legal and partner work before a
  public launch; the code does not stand in for them.
- MinIO's maintenance status (risk R-06) no longer affects production.
