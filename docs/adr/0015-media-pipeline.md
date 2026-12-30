# ADR 0015: Media pipeline (scan, transcode, publish)

- Status: Accepted 2026-12-09 (build team, under the product owner's
  standing instruction to decide technical questions)
- Related: architecture "Upload to publish" sequence, ADR 0009 and ADR 0013
  (outbox, JetStream), ADR 0014 (search), risk R-02 (GPU)

## Context

Uploads have stopped at state `uploaded` since Gate C; a development
script published them without scanning or transcoding, so nothing could
play. The architecture's sequence is: video.uploaded, media-worker scans
with ClamAV, transcodes with FFmpeg to HLS and thumbnails, publishes
video.transcoded, core-api applies the moderation gate and publishes.

## Decision

- **media-worker is its own binary and image** (`backend/cmd/media-worker`,
  `internal/media`), because it needs FFmpeg, CPU and scratch disk and
  scales apart from the API. It has no database login. It consumes
  `video.uploaded` and `video.removed` (durable consumer `media-worker`)
  and publishes results straight to JetStream: `media.transcoded` and
  `media.rejected`, each with a fixed message ID per video and outcome, so
  a retried job is stored once.
- **Scan first.** The original is streamed to clamd (INSTREAM). Infected
  files are never decoded: they move to the `restricted` bucket and the
  video is rejected with reason `infected`.
- **Only known containers are decoded.** ffprobe and ffmpeg run with
  `-protocol_whitelist file` and `-format_whitelist
  mov,mp4,m4a,3gp,3g2,mj2,matroska,webm`, so an upload that is really a
  playlist or another format cannot make FFmpeg open other files or URLs.
  Anything else, or a file with no video stream, is rejected with reason
  `unreadable` and moved to `restricted`.
- **Output**: HLS (H.264 main, AAC stereo, 4-second segments) at 1080p, 720p and
  360p on the short side, never upscaled (a smaller source gets one
  rendition), plus `master.m3u8` and `thumb.jpg` (360p, at 1 s). Files go
  to the `media` bucket under `videos/<video id>/<media token>/`. The clean
  original moves to `originals` for later re-transcoding.
- **core-api applies results** (consumer `content-media`): a transcoded
  video whose folder matches its own token is published in one transaction
  with `video.published`; a rejected one becomes `rejected` with
  `video.rejected`, and the creator gets an `upload_rejected` notification.
  Results for videos no longer in state `uploaded` change nothing.
- **Moderation gate**: no automated policy check is defined in the sources,
  so a clean, readable video is published at once (OQ-M1). Reports and
  moderator removal still apply.
- **Serving**: anyone may GET objects under `media/videos/` (bucket policy;
  listing is refused). The folder carries `media_token`, a random 128-bit
  value created with the video and shown only in a published video's
  `playback` URLs. When a moderator removes a video, the worker moves its
  folder out of public reach, and back if the video is restored (ADR 0067). The dev gateway serves `/media/videos/` read-only with CORS.
- **Long jobs**: every JetStream handler now sends "in progress" every 10
  seconds, so a transcode longer than the 30-second ack wait is not
  redelivered while it runs.
- **Least privilege**: media-worker has its own NATS user (publish only
  `loop.media.>` and its consumer's API subjects) and MinIO user (read and
  delete quarantine; write media, originals and restricted).
- **Image**: distroless static, non-root, read-only root filesystem, with
  statically linked `ffmpeg`/`ffprobe` copied from `mwader/static-ffmpeg`
  (pinned by digest). ClamAV runs from the official `clamav/clamav-debian` image (amd64 and arm64),
  which ships signatures; freshclam keeps them current.

## Consequences

- Seed data, the smoke test and the browser tests upload a real 2-second
  clip (`backend/internal/media/testdata/clip.mp4`) and wait for the
  pipeline; `dev-publish.sh` remains only for a stack run without the
  worker.
- The smoke test (and so the CI stack job) also uploads the EICAR test
  file through the real ClamAV container and checks that the video is
  rejected as `infected` and that the original is in `restricted` only.
- Transcoding is CPU only; GPU (R-02) can replace the encoder flags later
  without changing the contract.
- A transcode that fails is treated as unreadable (not retried forever);
  download, scan and storage errors are retried (up to 20 deliveries).

## Open questions

- OQ-M1: Which automated checks (if any) must pass before publishing:
  nudity or violence classifiers, caption keyword lists, new-account
  holds? Applied default (2026-12-11, open decisions doc): a clean scan
  plus the caption rules, and a new-account hold. The first 3 videos of
  an account under 24 hours old (`LOOP_NEW_ACCOUNT_HOLD`, 0s turns it
  off; dev compose uses 0s) become `in_review` instead of `published`,
  with a system report "New account review" in the moderation queue.
  Only the creator and moderators can see them (with playback). Closing
  that report with no violation publishes the video (`video.published`);
  action taken removes it. Classifiers remain open.
- OQ-M2: Limits on duration and resolution, and whether a 1080p rung is
  wanted. Applied default (2026-12-11, open decisions doc): videos up to
  10 minutes (longer ones are rejected as `too_long`), and a 1080p rung
  (5 Mbit/s) above 720p and 360p for sources at least 1080 px on the
  short side.
- OQ-M3: The static FFmpeg build includes libx264 (GPL). Confirm this is
  acceptable for on-prem distribution, or choose an LGPL build with a
  hardware or licensed encoder.
- OQ-M4: Retention for `originals` and `restricted` (infected files), and
  who may read `restricted`. Applied default (2026-12-11): `quarantine`
  and `restricted` objects expire after 30 days (bucket lifecycle,
  `infra/compose/minio/expire-30d.json`, applied by minio-init; set the
  same rule on the production object store). Originals and HLS stay while
  the video exists; videos are never hard-deleted yet, so the "plus 30
  days" rule waits for account deletion. Only media-worker can write
  `restricted` and nobody but the storage admin can read it.
