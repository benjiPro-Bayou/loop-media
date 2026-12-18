# ADR 0047: Joining Duet and Stitch videos

- Status: Accepted 2026-12-18 (built as part of "Not built yet in the
  apps", under Sol's standing mandate)
- Related: ADR 0042 (privacy settings), ADR 0045 (post options),
  ADR 0046 (edits)

## Context

The phone's Duet and Stitch screen recorded the creator's side, but the
upload was published alone: nothing joined it with the original, and the
"Allow Duet and Stitch" switch and privacy settings were not enforced.

## Decision

- **The upload names the other video.** `POST /videos/uploads` takes
  `remix` (`video_id`, `kind` duet or stitch, Duet `layout` side, stack or
  react and `swap`, Stitch `stitch_ms` 1 to 5 s). It is stored as
  `content.videos.remix_of` and `remix` (migration 00008) and shown on
  `Video.remix`. Only video uploads can be remixes.
- **Who may remix.** The other video must be published, for everyone,
  with "Allow Duet and Stitch" on, and its creator's `privacy.duet` or
  `privacy.stitch` setting (everyone, friends, no one) must allow the
  caller. A block either way, or a video that is gone, returns 422
  `remix-unavailable`; a refusal by the switch or the setting returns 422
  `remix-not-allowed`. Creators can always remix their own videos.
- **The worker joins renditions, not originals.** `video.uploaded`
  carries the source's media prefix. The worker downloads only the
  segments it needs of one rendition (the smallest at least 720 p on its
  short side), so the join shows the original as published, with its
  look and edits, and never reads another creator's original file. Key
  shapes are checked by regular expression before any download.
- **Order.** After the creator's own trim, speed, voice, sound and look,
  and before text, stickers and captions (so they can span both halves).
- **Output** is always 1080x1920 at 30 fps. Duet: side by side (each half
  cropped to 540x960, letterboxed), stacked (1080x960 each) or react (the
  original full screen, the creator in a framed picture-in-picture);
  swap puts the other first. The Duet lasts as long as the creator's
  clip; a shorter original holds its last frame. Both audio tracks are
  mixed. Stitch: the original's first seconds, then the creator's clip.
- **Failure is soft**, as for looks and edits: a join that fails is
  logged and the upload is published on its own. A source removed before
  processing also publishes the upload alone.
- **Phone.** The Duet screen plays the original (muted) beside the
  camera, restarting with each take; Stitch picks 1 to 5 seconds and
  loops that clip. The Post screen shows "Duet with @handle". The feed
  and the web video page link a remix to its original.

## Consequences

- Remixes of a video survive its removal (`remix_of` is set to null on
  delete; the joined media is already baked).
- The original's creator is not notified yet.

## Open questions

- OQ-RX1: Notify the original's creator of a Duet or Stitch (in Activity)?
- OQ-RX2: Should removing the original also take down remixes that show it?
