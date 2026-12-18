# ADR 0045: Post options: cover, location, audience, comments, schedule

- Status: Accepted 2026-12-13 (built as part of "Not built yet in the
  apps", under Sol's standing mandate)
- Related: ADR 0015 (new-account hold), ADR 0039 (camera looks), ADR 0041
  (sounds and playlists), ADR 0042 (settings)

## Context

The upload studio (web W5) and the phone's Post screen drew a cover
picker, a location, "Who can watch", comment and Duet & Stitch switches
and a schedule, but the API had nowhere to keep them: the phone saved
them as local defaults that changed nothing.

## Decision

- **Per-video options** on `content.videos` (migration 00006): `audience`
  (everyone, friends, only_me), `allow_comments`, `allow_duet`, `location`
  (a free-text place name, at most 60 characters, no coordinates),
  `cover_ms` and `publish_at`. They are sent with `POST /videos/uploads`
  and returned on `Video`. `PATCH /videos/{id}` lets the creator change
  audience, switches and location later.
- **Audience.** Friends means the creator and the viewer follow each
  other. Only videos for everyone are in For You, search, sound pages,
  playlists and trending, and only they can be promoted. Profiles show
  friends' videos to friends. Other viewers get 404, as for an
  unpublished video. `video.published` carries `audience`; search
  deletes a video that is not for everyone, and a changed audience writes
  `video.published` again with `update: true` so mentions are not sent
  twice. A video for only the creator mentions nobody.
- **Comments off** returns 422 `comments-off` to everyone but the
  creator. **Duet & Stitch off** is stored now and enforced when joining
  Duet and Stitch videos ships (it has no other effect yet).
- **Cover** is a time, not an image: `video.uploaded` carries `cover_ms`
  and the media worker cuts `thumb.jpg` there (after the look is baked,
  so the cover shows it). Past the end, the default 1 s frame is used.
- **Schedule.** `publish_at` must be 15 minutes to 30 days ahead (422
  `schedule-out-of-range`). A processed video with a future `publish_at`
  goes to the new state `scheduled` (visible to its creator only) instead
  of `published`; core-api publishes due videos once a minute
  (`content.PublishDue`) and writes `video.published` then, with
  `published_at` = the scheduled time. The new-account hold still comes
  first: a released video whose time is still ahead waits for it.

## Consequences

- Web upload studio: cover slider over a local preview of the file,
  location, "Who can watch", switches and a date-time schedule. Phone
  Post screen: cover picker (paused frame, presets and fine steps),
  location, the same switches (still remembered as defaults) and schedule
  presets. Feed and video page show the location; the comment box says
  when comments are off.
- Scheduled times are accurate to about a minute.

## Open questions

- OQ-PO1: should a creator be able to change or cancel a schedule after
  upload? Today only by deleting the post (not built) or waiting.
- OQ-PO2: should locations be picked from a place list (needs a geodata
  provider) rather than typed?
