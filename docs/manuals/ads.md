# Ads operations manual

Audience: ads operations staff. Needs the `ads` role and an OTP app; the
portal asks for a sign-in with OTP in the last 5 minutes. On the
development stack the `staff` user has the role. Portal:
http://localhost:3004 (ADR 0019).

## The overview

The tiles at the top show the creatives waiting for review and how long
the oldest has waited, decisions in the last 30 days with the most used
reject reason, advertisers waiting for business verification (KYB), and
approved campaigns running today. The tabs below are Creative review,
Advertisers and Campaigns.

## Advertisers

1. **Register advertiser**: business name, category, country (two
   letters) and the Loop account ID whose videos it will promote. One
   advertiser per account.
2. Check the business documents outside Loop, then **Verify** (say what
   you checked) or **Reject** (say why). The note is kept with the
   decision and in the audit log.

Financial services and health advertisers are marked **Restricted**: take
extra care (open question OQ-A5).

## Campaigns

**New campaign**: advertiser, name, format (Spark ad promotes the
advertiser's own post; In-feed is a separate ad slot), the video ID of a
published video of the advertiser's own account, an https landing page,
countries (for example `US, CA`), minimum age (18 or older), budget and
dates. It goes to the review queue.

Approved campaigns can be **paused** and **resumed** from the Campaigns
tab. Nothing is charged yet: billing is an open question (OQ-A1).

## Creative review

The queue is oldest first. Each card plays the promoted video and shows
the advertiser, category, countries, budget, dates, age and landing page.

- **Approve** is only available once the advertiser is verified.
- **Reject** needs a reason: misleading claims, restricted category,
  appeals to minors, landing page problem, brand safety, creative quality
  or other. Add a note for the advertiser if it helps.

Rejected campaigns cannot be reopened; the advertiser submits a new one.
