# ADR 0048: LIVE reconnect grace and adaptive bitrate

- Status: Accepted 2026-12-18 (built as part of "Not built yet in the
  apps", under Sol's standing mandate; answers OQ-P2 and OQ-P3 of ADR 0040)
- Related: ADR 0020 (LIVE), ADR 0040 (phone publishing)

## Context

A phone on mobile data loses its connection for a few seconds now and
then. The media server then sends "closing" and core-api ended the LIVE
at once: viewers were dropped and the creator had to start a new LIVE.
The encoder also sent 2.5 Mbit/s whatever the network carried, dropping
frames until the next keyframe when it could not keep up.

## Decision

- **Reconnect grace, server side.** "closing" from the media server no
  longer ends a LIVE stream: it sets `live.streams.disconnected_at`
  (migration 00004) and the stream stays LIVE. The same stream key is
  admitted again while the stream is LIVE, which clears the mark. A
  sweep in core-api every 5 seconds ends streams whose encoder has been
  gone for more than 30 seconds (`live.ReconnectGrace`) and writes
  `live.ended` as before. `LiveStream.reconnecting` is true meanwhile;
  viewers on the phone and the web see "The host's connection dropped.
  Reconnecting…". End LIVE by the creator and moderator stops work as
  before at any time.
- **Reconnect, phone side.** When the RTMP connection fails after the
  stream got through once, the phone tears down the encoder and tries
  again with the same key after 1, 2, then every 4 seconds, for up to 25
  seconds (inside the server's 30), showing "Your connection dropped.
  Reconnecting… viewers are waiting". A stream that never got through
  fails at once, as before.
- **Adaptive bitrate.** Once a second the pipeline reads the publisher's
  dropped-frame count and send queue (`Bitrate.java`). A drop or more
  than 750 KB queued cuts the encoder bitrate by 30% (floor 500 kbit/s);
  five calm seconds raise it by 15% up to 2.5 Mbit/s. The encoder runs in
  VBR mode so `PARAMETER_KEY_VIDEO_BITRATE` takes effect. Resolution and
  frame rate stay 720x1280 at 30. Below 2 Mbit/s the creator sees "Weak
  connection: sending lower quality".

## Consequences

- A stream whose phone vanished for good stays listed as LIVE for up to
  30 seconds longer than before.
- Viewers' players stall during a drop and resume when the encoder is
  back (the output keeps its name, the stream ID).

## Tests

- Integration: `TestLiveEncoderDisconnectEndsTheStream` covers mark,
  re-admission, a sweep inside the grace and the end after it.
- JVM: `modules/loop-live/test/BitrateCheck.java` (run by
  `scripts/rtmp-check.sh`, also in CI) covers cut, floor and recovery.
