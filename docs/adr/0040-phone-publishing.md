# ADR 0040: Go LIVE from the phone (LIVE phase 2)

- Status: Accepted 2026-12-13 (Sol asked for phone streaming for Go LIVE
  and chose "the phone applies the look")
- Related: ADR 0020 (LIVE phase 1, OQ-L3), ADR 0039 (camera looks)

## Context

Phase 1 (ADR 0020) needs an external encoder such as OBS: the phone shows
a server address and stream key. The Go LIVE preview already shows the
camera look (ADR 0039), but viewers saw only what the encoder sent. Sol
asked for streaming from the phone, with viewers seeing the same look the
creator sees, face slimming included.

Options for the look: bake it on the server (OME would have to transcode
every stream through FFmpeg, adding cost and delay) or apply it on the
phone before encoding. Options for the transport: WebRTC/WHIP to OME or
RTMP(S), which OME already ingests with the admission webhook, stream keys
and the live-tls front (ADR 0020).

The common Android RTMP libraries (RootEncoder and others) are published
on JitPack only, and StreamPack's camera preview bypasses its effect
processor, so the creator would not see what viewers get.

## Decision

- **The phone applies the look and publishes RTMPS.** A local Expo module,
  `frontend/apps/mobile-client/modules/loop-live` (Android), owns the
  camera while Go LIVE is open:
  - Camera2 frames go into a GL external texture; one GL thread draws them
    upright and unmirrored at 720x1280, runs the look shader, then copies
    the result to the H.264 encoder (MediaCodec, Baseline, 2.5 Mbit/s,
    30 fps, keyframe every 2 s) and, mirrored for the front camera, to the
    screen. The creator's screen and the stream are the same pixels.
  - The look shader is `LOOK_GLSL`, translated at build time from the same
    `LOOK_SKSL` source the preview uses (`src/lib/lookShader.ts`), with
    the uniforms from `lookUniforms()`. `scripts/look-glsl.test.mjs`
    compiles it as GLSL ES 1.0 (WebGL in Chromium) and checks every look
    against the SkSL preview (mean difference under 2/255).
  - Face slimming: every third frame a 270x480 copy is read back and ML
    Kit (the detector the preview uses) finds faces; `FaceTracker` smooths
    them exactly like the preview and the media worker.
  - Audio: microphone (camcorder source) to AAC-LC 44.1 kHz mono,
    128 kbit/s; silence when muted or without microphone access.
  - Transport: a small RTMP(S) publisher in plain Java (`RtmpPublisher`,
    no third-party library): handshake, connect, createStream, publish,
    FLV tags, acknowledgements and pings. TLS checks the host name. When
    the network falls behind, delta frames are dropped up to the next
    keyframe rather than letting delay grow. On End LIVE it sends
    FCUnpublish and deleteStream so OME ends the stream at once.
  - While LIVE with no camera frames (app in the background, camera
    switching) the last picture is sent again at 10 fps so the stream
    stays up; the camera comes back when the app does.
- **Server unchanged.** The phone uses the same one-time stream key and
  ingest URL as an external encoder; admission, followers-only tickets,
  moderation and End LIVE work as in ADR 0020.
- **Go LIVE screen.** On Android the camera stage is the LIVE camera from
  the start, Go LIVE streams straight away, and the screen shows the
  connection state, LIVE time, viewers, a mute toggle and End LIVE. If the
  stream can't connect: Try again, or "Use another app" for the OBS
  server and key. iOS and the web build keep phase 1 (an iOS encoder is a
  separate piece of work).
- **Tests.** `scripts/rtmp-check.sh` streams H.264 + AAC through the Java
  publisher to an FFmpeg RTMP listener and checks every frame decodes; it
  was also run against OME v0.21.3, which played the stream back over
  LL-HLS. The CI emulator job runs it, then goes LIVE from the emulator's
  camera (`camera-lab?live=1&publish=…`) to a listener on the runner and
  checks the stream is H.264 720x1280 plus AAC, has a real picture, and
  that Mono is in the streamed pixels.

## Consequences

- Viewers see the look and slimming the creator sees, with no server
  transcoding. Encoding costs phone battery and heat; 720p30 at 2.5 Mbit/s
  is a middle setting most phones from the last five years handle.
- The app holds one more native module (Java/Kotlin, no new third-party
  dependency besides ML Kit, already present).
- If the connection drops, OME ends the stream (ADR 0020: a closed
  encoder ends the LIVE and the key can't restart it). The creator starts
  a new LIVE. See OQ-P2.
- Devices whose GPU can't compile the look shader (no highp floats in
  fragment shaders) stream without the look; the state reports it.

## Open questions

- OQ-P1 (answered by ADR 0049): iOS phone publishing (AVFoundation + Metal or the same GLSL via
  ANGLE, VideoToolbox, the same RTMP publisher ported to Swift).
- OQ-P2 (answered by ADR 0048): Reconnect grace: let a stream survive a short network drop (keep
  the key valid for, say, 30 seconds after a disconnect) instead of
  ending the LIVE.
- OQ-P3 (answered by ADR 0048): Adaptive bitrate: lower the encoder bitrate when frames are being
  dropped, rather than only dropping to the next keyframe.
