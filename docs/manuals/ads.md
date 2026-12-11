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
countries (for example `US, CA`), minimum age (18 or older), budget,
dates and, under Brand safety, hashtags the ad must never appear next to
(up to 20, for example `#news, #crash`). It goes to the review queue.

## Where ads appear

Approved campaigns of verified advertisers are shown in the For You feed:
one ad after every 8 videos, each campaign at most 3 times a day to the
same person, and only to adults in the campaign's countries who are at
least its minimum age. An ad is never placed next to a video that has an
open report or that uses one of the campaign's excluded hashtags. Viewers
see "Sponsored" and a "Learn more" link to the landing page.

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
