# ADR 0046: Edit tools, camera speed, photo and text posts

- Status: Accepted 2026-12-18 (built as part of "Not built yet in the
  apps", under Sol's standing mandate)
- Related: ADR 0039 (camera looks), ADR 0041 (sounds), ADR 0045 (post
  options)

## Context

The phone's camera and Edit screens drew a speed control, Photo and Text
modes, and Text, Stickers, Voice, Captions and Trim tools, but none of
them did anything: the upload API took only a finished video file.

## Decision

- **The phone sends a description, the media worker renders it.** The
  phone keeps the original clip and sends an `edit` object with
  `POST /videos/uploads` (`VideoEdit`: speed, trim start and end, voice,
  texts, stickers, captions, and for photo and text posts duration and
  background). It is stored in `content.videos.edit` (migration 00007) and
  carried on `video.uploaded`. The worker applies it with FFmpeg before
  the look and the transcode, in this order: render photo or text post,
  trim and speed, dub, look, overlays, transcode. One pipeline means the
  web, phone and any later client get the same result, and the original
  stays untouched until the worker has the file.
- **Limits** (`media.Edit.Clean`, silently applied): speed 0.25 to 4,
  at most 10 texts and 10 stickers of 100 characters, 50 captions of 120
  characters, text posts 300 characters, photo and text posts 3 to 15 s.
  Positions are fractions of the frame (0 to 1), so they do not depend on
  the phone's screen size.
- **Catalogues, not free assets.** Voices (chipmunk, deep, robot, echo,
  megaphone), stickers (wow, lol, omg, love, yum, new, hot, follow, drawn
  as text badges) and backgrounds are fixed lists kept in the same order
  on the phone (`src/lib/edit.ts`) and the worker (`internal/media/edit.go`).
  Unknown names are dropped.
- **Fonts.** Noto Sans Bold and Noto Sans Ethiopic Bold (SIL OFL, licence
  in `internal/media/fonts/OFL.txt`) are embedded in the worker. Each line
  is drawn with the font for its script, so Amharic and Latin can share a
  post.
- **Photo and text posts are videos.** `content_type` accepts
  `image/jpeg`, `image/png` (at most 20 MB, decoded in Go and re-encoded,
  at most 8192x8192 pixels) and `text/plain` (at most 4 KB). The worker
  turns them into a 1080x1920 clip with silent audio, so the feed, LIVE
  pins, ads and moderation need no new media type.
- **Failure is soft.** A step that fails is logged and skipped; the
  video is still published, as the creator recorded it.
- **Camera speed** is part of the edit (0.5x, 1x, 2x, 3x), applied after
  recording, not by changing the capture frame rate.

## Consequences

- Nothing about an edit is lost if the worker is upgraded: stored edits
  can be re-rendered from the original.
- Text effects are flat (no animation); animated and AR effects are a
  separate item.
- The phone preview draws overlays with React Native, the worker with
  FFmpeg drawtext, so small differences in line breaks are possible.

## Open questions

- OQ-ED1: Should Voice also offer pitch only, without the effect, and
  should the original audio be kept for a later "remove effect"?
- OQ-ED2: Multi-photo posts (a slideshow) are not built; one photo per
  post for now.
