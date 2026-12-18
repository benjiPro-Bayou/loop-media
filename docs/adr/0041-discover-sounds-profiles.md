# ADR 0041: Discover trends, sounds, LIVE search and profile extras

- Status: Accepted 2026-12-13 (Sol asked for every item in "Not built yet
  in the apps" to be built; the defaults below were chosen under Sol's
  standing mandate to decide as senior developer)
- Related: ADR 0014 (search), ADR 0015 (media pipeline), ADR 0024 (rules
  and filters), ADR 0039 (camera looks)

## Context

Four phone features still showed sample data in test builds and an empty
state in release builds: trending hashtags and sounds on Discover, the
Sounds and LIVE tabs of search, the sounds picker in the camera, and the
bio, link and playlists on profiles. There was no sound catalogue at all,
and no licensed music library (that is an open business question).

## Decision

- **Original sounds.** The media worker now writes `audio.m4a` (AAC, 128
  kbit/s, stereo) next to the HLS ladder when a video has audio, and names
  it in `media.transcoded` (`audio_key`). When core-api publishes the
  video it creates the creator's original sound (`content.sounds`, one per
  source video, titled `original sound - @handle`) and points the video's
  `sound_id` at it. A sound is listed only while its source video is
  published, so removing the video unlists the sound everywhere.
- **Using a sound.** `POST /videos/uploads` takes `sound_id`; an unknown or
  unlisted one is 422 `sound-unavailable`. `video.uploaded` carries the
  sound's audio key, and the worker swaps the recorded audio for it
  (looped and cut to the video's length, video stream copied) before the
  look is baked. Only keys shaped like another video's `audio.m4a` are
  read. A failed swap publishes the recording as it was. A video made with
  a picked sound does not get an original sound of its own.
- **Trends.** `GET /discover/trends` returns up to 10 hashtags (an
  OpenSearch terms aggregation over videos published in the last 7 days)
  and up to 10 sounds (ranked by published videos made with them in the
  same window).
- **Search.** `GET /search/sounds` matches sound titles (so `@handle`
  finds a creator's sounds); `GET /search/live` matches the title or
  topic of streams that are live now, or their creator found by the
  people search.
- **Profile extras.** `PATCH /users/me` edits the display name (30
  characters), bio (80) and one https link (200). All three pass the
  caption filter, so a block rule or a blocked domain refuses them. Bio
  and link are returned on `User` and `UserProfile`.
- **Playlists.** A creator groups their own published videos: up to 50
  playlists of up to 500 videos, names of 40 characters through the
  caption filter. Anyone signed in can see them on the profile.
- **Phone.** Discover shows real trends with a row of videos each;
  search's Sounds and LIVE tabs, the sounds picker and a new sound page
  read the API, with audio previews; profile pages show bio, link and
  playlists, and the owner edits them (Settings > Edit profile, New
  playlist). A Watch screen pages through a sound's, hashtag's,
  playlist's or profile's videos. Saved sounds stay on the phone.

## Consequences

- Every new video with audio stores one more small object (about 1 MB per
  minute). Videos published before this change have no original sound.
- The sound catalogue is only creators' own audio. Licensed music needs a
  rights holder and a contract (OQ-SN1).
- Trends count videos, not views; a view-weighted ranking can come with
  the recommendation work.

## Open questions

- OQ-SN1: a licensed music library (who supplies it, per-country rights).
- OQ-SN2: should creators be able to turn off reuse of their original
  sound? Default: reuse is allowed, as on comparable apps.
