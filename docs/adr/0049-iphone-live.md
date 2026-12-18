# ADR 0049: Go LIVE from the iPhone camera

- Status: Accepted 2026-12-18 (built as part of "Not built yet in the
  apps", under Sol's standing mandate; answers OQ-P1 of ADR 0040)
- Related: ADR 0039 (camera looks), ADR 0040 (phone publishing),
  ADR 0048 (reconnect, adaptive bitrate)

## Context

Android creators stream straight from the phone with their look; iPhone
creators had to use an external encoder such as OBS.

## Decision

- **Same native view, same JavaScript.** `modules/loop-live` gains an
  `ios/` folder with a `LoopLive` Expo module and view that take the same
  props (`facing`, `muted`, `look`), functions (`publish`, `stop`) and
  `onStatus` states as Android. `LiveStage.ios.tsx` re-exports the
  Android stage, so Go LIVE, reconnect notes and the quality note work
  unchanged.
- **Camera.** AVCaptureSession at 1280x720, rotated upright and
  unmirrored, cropped to 720x1280; the preview layer
  (`AVSampleBufferDisplayLayer`) mirrors the front camera, as on Android.
- **The same look shader.** The picture runs through the very GLSL that
  `lookShader.ts` generates for Android, on OpenGL ES 2 with
  CoreVideo texture caches, rendering into IOSurface pixel buffers that
  go to both the screen and the encoder. OpenGL ES is deprecated on iOS
  but still shipped; it keeps one shader for both phones and the
  server's parity tests. Moving to Metal is a later change (OQ-IL1).
  Face slimming needs face positions; the iPhone runs the shader without
  them for now, so slimming is not applied on iPhone LIVE (OQ-IL2).
- **Encoding.** VideoToolbox H.264 Baseline, real time, no frame
  reordering, keyframe every 2 s, average bitrate from the adaptive
  bitrate controller; AVAudioConverter AAC-LC 44.1 kHz mono 128 kbit/s
  (silence when muted).
- **Publisher.** `RtmpPublisher.swift` is a line-for-line port of the
  Java publisher (handshake, connect, createStream, publish, chunking,
  acknowledgements, pings, drop-to-keyframe), over Network.framework
  (TLS with system trust for rtmps). Reconnect and adaptive bitrate follow
  ADR 0048 exactly (`Bitrate.swift` = `Bitrate.java`).
- **Tests.** The Foundation-only Swift files (AMF0, FLV, Bitrate,
  publisher) compile on Linux with the official Swift image and stream 6
  seconds of H.264 + AAC to an FFmpeg RTMP listener
  (`scripts/rtmp-check-swift.sh`, in the android workflow): all 180 video
  and 260 audio frames arrive and decode. A new `ios` workflow builds the
  app for the simulator on macOS when the iPhone module changes.

## Consequences

- The camera, GL and encoder code (`LivePipeline.swift`, `Gl.swift`,
  `AacEncoder.swift`) is checked by the compiler in CI but has not yet
  run on a real iPhone: testers should go LIVE from an iPhone and check
  the look, orientation and audio before release.
- macOS CI minutes cost more; the `ios` workflow only runs when the
  iPhone module changes, or by hand.

## Open questions

- OQ-IL1: Move the iPhone look from OpenGL ES to Metal (a second shader
  generated from the same SkSL)?
- OQ-IL2: Face tracking for slimming on iPhone (Vision framework)?
