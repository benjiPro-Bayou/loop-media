# ADR 0021: Creator analytics, phase 1

- Status: Accepted 2026-12-10 (build team, under the product owner's
  standing instruction to decide technical questions)
- Related: Gate A Q9 (ClickHouse waits for its own phase), ADR 0013
  (outbox and JetStream), ADR 0020 (LIVE), design screens 21 Analytics
  (phone) and WG7 Studio analytics (web)

## Context

The phone screen 21 and the web screen WG7 show a creator their views,
profile views, likes, comments and new followers against the period before,
a daily views chart, traffic sources, audience age and top locations, top
posts with average watch time, and tabs for Content, Viewers, Followers,
LIVE and Earnings. Nothing recorded views yet: the apps played videos but
told no one. The architecture puts analytics in ClickHouse, but Gate A Q9
keeps ClickHouse out until its phase.

## Decision

- **New module `analytics`** (schema `analytics` in PostgreSQL). It keeps
  three tables: `video_views`, `profile_views` and `engagements`. They
  carry ids from other modules but no cross-module keys.
- **Views are reported by the apps.**
  - `POST /v1/videos/{id}/views` takes a source (feed, profile, search,
    link, other) and the time on screen, up to one hour. The apps send it
    when the viewer leaves a video after at least one second on screen,
    or when the browser tab is hidden.
  - `POST /v1/users/{id}/profile-views` is sent when a profile opens.
  - One view counts per viewer, video and 30-minute window. A later report
    in the same window only raises the watch time. Both calls are naturally
    idempotent and answer 204.
  - A creator's own views are not counted.
  - Views of videos that are not published are refused: 409 for the
    creator, 404 for anyone else, who cannot see the video.
- **Likes, comments and new followers are counted from events.** The
  `analytics` JetStream consumer reads `video.liked`, `comment.created` and
  `user.followed`. Each event is stored by its id, so a redelivered event
  is not counted twice. Creators' own likes and comments are not counted.
- **`GET /v1/analytics/overview?days=7|28|60`** returns the caller's own
  figures, always computed from the caller's token:
  - totals for the period and for the period before it;
  - average watch time;
  - one row per UTC day;
  - views per traffic source;
  - the ten most viewed videos.
- **Retention.** core-api deletes raw view rows older than 90 days, once an
  hour. Engagement rows are small and are kept.
- **Screens.**
  - Phone screen 21 has the Overview, Content, Followers and LIVE tabs.
    LIVE lists the creator's streams with peak viewers.
  - Web Studio analytics is at `/studio/analytics`, with the same tabs and
    a period picker. It is in the web menu as **Analytics**.
  - The phone feed reports views with the source `feed`, and profiles
    report profile views. The web feed reports `feed` and the video page
    reports `link`.

## Consequences

- Creators see real figures as soon as people watch. The integration test
  `TestCreatorAnalytics` and the web e2e test `studio-analytics.spec.ts`
  cover recording, deduplication, own-view exclusion, events and the
  screens.
- Left out of the screens rather than shown as fake:
  - The Viewers tab (audience age, gender, top locations). Loop does not
    collect age or location, so this needs a consent decision (OQ-AN2).
  - The Earnings tab. Creator earnings come with coins and gifts, and the
    coins purchase is still open (Gate A Q4).
  - Follower totals over time. Unfollows are not events yet, so the
    screens show new followers only.
- View counts trust the apps. A modified client could inflate them within
  the 30-minute window per account. There is no bot or fraud filtering
  (OQ-AN4).
- PostgreSQL is enough for the development stack and early load. Queries
  read the creator's own rows by index. Heavy use needs ClickHouse
  (OQ-AN1).

## Open questions

- OQ-AN1: When should analytics move to ClickHouse (Gate A Q9), and should
  view events then go through JetStream instead of straight to core-api?
- OQ-AN2: Audience demographics. Should the app ask for age or region,
  with what consent and legal basis, and from what minimum audience size
  can figures be shown without identifying people?
- OQ-AN3: Is 90 days the right retention for raw views, and how long
  should daily totals be kept once ClickHouse aggregates them?
- OQ-AN4: Which view-fraud rules are needed (rate per account or device,
  minimum watch time per video length, bot signals)?
- OQ-AN5: Earnings tab contents once coins and gifts exist (gross, fees,
  payouts), and whether it belongs in analytics or in finance.
