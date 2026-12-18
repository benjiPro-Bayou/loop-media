# ADR 0056: For You ranking, with Amharic

- Status: Accepted
- Date: 2026-12-18
- Builds on: ADR 0019 (ads in the feed), ADR 0021 (analytics), ADR 0042 (settings)
- Decision D8 of the implementation plan (release 3, first item), accepted by Sol on 18 Dec 2026

## Context

`GET /v1/feed` listed published videos newest first. Release 3 starts with
a real For You feed, and Ethiopia is the first market (D12), so Amharic
videos must reach Amharic viewers. The contract of `/feed` stays as it is:
a page of videos and an opaque `next_cursor`.

## Decision

1. **Ranked scroll.** The first page of a scroll fixes a time `asOf`. The
   candidates are the videos published for everyone in the 30 days up to
   `asOf` (at most 1,500, newest first). Their likes, comments, saves,
   views and watch time are counted **only up to `asOf`**, as are the
   viewer's follows and views, so every page of one scroll ranks the
   same list and nothing repeats. The cursor holds `asOf` and an offset.
   When the ranked list runs out the feed carries on with older videos,
   newest first. Cursors from before this change keep working (time order).
2. **Score** (`internal/feed/rank.go`), plain weights staff can reason about:
   - engagement `1 + ln(1 + likes + 2·comments + 3·saves + 0.1·views)`;
   - watch quality: average share watched (from 5 views on) moves it by 0.5x to 2x;
   - age: divided by `(hours + 2)^1.15`;
   - x1.6 for creators the viewer follows; x1.3 when the caption matches an
     interest; topic levels "less"/"more" x0.4/x1.6;
   - language: x1.4 when the caption's script is one of the viewer's
     languages, x0.6 when it is another;
   - x0.15 for videos the viewer watched in the last 3 days;
   - a ±15% jitter fixed per viewer, video and day, so viewers do not all
     see the same order;
   - the viewer's own posts from the last 10 minutes come first, newest
     first.
   Videos of blocked users (either way) are left out, and one creator does
   not appear twice within three places when anything else is left.
3. **Languages.** Captions carry no language tag, and Amharic and Tigrinya
   share the Ge'ez script, so the feed matches by script: Ethiopic (am, ti)
   or Latin (en, om, so). Viewers pick video languages in Settings
   (`content.languages`, optional, one of am, en, om, ti, so). With none
   picked, viewers in Ethiopia get Amharic, English and Afaan Oromo;
   others English.
4. **Amharic app text.** The phone app has an app-language setting
   (English or አማርኛ, kept on the phone, starting from the phone's
   language). Tabs, the feed, Settings and the new Language screen are in
   Amharic first; other screens fall back to English key by key
   (`src/lib/i18n.ts`). The web font stack falls back to Noto Sans
   Ethiopic, Nyala or Ebrima for Ge'ez text.
5. **Cost.** One scroll costs one candidate query and two counting
   queries. Scrolls starting close together can share them (`ShareFor`,
   off at launch so a new post shows in the next scroll at once). A new index on
   `analytics.video_views (viewer_id, viewed_at)` serves the "watched"
   lookup. `LOOP_FEED_RANKING=off` is a kill switch back to newest first.

## Consequences

- A just-published video is in the next scroll, not the current one.
- Sponsored videos are still placed every 8 videos on each page; a client
  may see the same sponsored video on two pages and should show it once
  (the phone app does).
- Ranking is a function of data already kept (likes, comments, saves,
  views up to 90 days); no new personal data is stored.

## Open questions

- OQ-FY1: tune the weights from launch metrics (completion, follows from
  For You, session length) and decide when to move to a learned model.
- OQ-FY2: Amharic text in the app needs review by a native speaker, and
  the remaining screens need translating, before the Ethiopia launch.
- OQ-FY3: let creators tag a video's language at upload, to tell Amharic
  from Tigrinya and Afaan Oromo from English.
