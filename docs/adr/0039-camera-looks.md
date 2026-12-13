# ADR 0039: Live camera filters, beauty and effects

- Status: Accepted 2026-12-12 (Sol asked for real-time filters in the
  camera, not post-recording only)
- Related: ADR 0015 (media pipeline), ADR 0020 (LIVE phase 1)

## Context

Create, Duet and Go LIVE showed Beauty, Filters and Effects as "coming
soon", and Edit listed Effects and Filters the same way. Creators expect
to see a look on the camera while they record, and the posted video must
carry it. Expo's camera gives no access to frames, and no React Native
library records a shader-processed camera stream to a file on both
platforms.

## Decision

- **A look** is one colour filter with a strength, beauty (edge-preserving
  skin smoothing, brightening and face slimming) and one effect. The catalogue (12
  filters, 6 effects) is `looks.json`, kept byte-identical in
  `frontend/apps/mobile-client/src/lib` and `backend/internal/media`; a Go
  test fails when they differ. Filters are colour transforms built from
  simple steps (saturate, contrast, brightness, channel gains, channel mix,
  sepia), so phone and server compute the same matrix.
- **Live preview on the phone**: the camera stage uses VisionCamera 5
  frame output into a Skia canvas (`react-native-vision-camera-skia`, with
  Reanimated/Worklets). One SkSL shader (`lookShader.ts`) draws the look on
  every frame in Create, Duet and the Go LIVE preview. Edit plays the clip
  through Skia's video decoder with the same shader. The web build keeps
  Expo's camera and shows no live look.
- **The output carries the look**: the recorder writes the plain camera
  video (VisionCamera records the sensor stream, not the Skia canvas). The
  upload sends the look (`StartUploadRequest.look`, schema `CameraLook`);
  core-api stores it in `content.videos.look` and puts it on
  `video.uploaded`. The media worker bakes it with FFmpeg into one
  high-quality intermediate before the HLS ladder, so every rendition and
  the thumbnail carry it. Gallery uploads get looks the same way (Post →
  Filters & effects → Edit).
- **Same maths on both sides**, in the same order: geometry effects
  (mirror, pixelate, RGB split), bilateral smoothing, the colour transform
  (FFmpeg applies it as a 33-point 3D LUT, because colorchannelmixer has
  no offsets and clips between steps), then vignette (FFmpeg's own
  formula), grain or glow. A CanvasKit test checks the shader compiles and
  matches the colour maths; rendering every look through both gave a mean
  difference of 0.6 to 3.8 levels out of 255 (H.264 4:2:0 rounding).
- **Safety**: FFmpeg only ever sees numbers the worker formats and fixed
  filter names; unknown ids are dropped and numbers clamped to 0..1. A look
  that fails to bake never costs the creator the video: the worker logs it
  and publishes the original.
- **Face slimming** (added after the first version, at Sol's request):
  on the phone, ML Kit (`react-native-vision-camera-face-detector`) finds
  faces with landmarks on a background worklet while slimming is on, one
  frame at a time so the preview never waits; the camera switches to YUV
  frames for it. Faces are tracked (each detection moves the nearest track
  halfway, two faces at most, dropped after six missed rounds) and the
  shader warps every sample: an ellipse 0.75 face widths wide, centred
  0.15 below the face centre, strongest at the jaw, pulling the cheeks
  towards the middle line. On the server, the worker decodes frames to raw
  RGB, finds faces every third frame with an embedded pico cascade
  (`internal/media/face`, from pigo, MIT), tracks them the same way and
  applies the same warp in Go before FFmpeg encodes the rest of the look.
  Gallery uploads therefore get slimming too. Edit previews the clip
  without slimming because it has no live face data; the panel says the
  posted video carries it.
- **Go LIVE**: on Android the phone streams itself (ADR 0040) and runs
  the same shader, translated to GLSL, before encoding, so viewers get the
  look. With an external encoder (iOS, or "Use another app") viewers see
  what that encoder sends; the panel says so.

## Consequences

- The app now needs VisionCamera 5 (Nitro modules), Skia, Reanimated 4 and
  Worklets. They are native modules, so looks work only in builds made with
  `expo prebuild` (the CI test APK and release builds), not in Expo Go.
- Android builds need minSdk 26 (Android 8.0, `plugins/with-min-sdk.js`):
  VisionCamera only compiles the HardwareBuffer frames Skia draws on when
  minSdk is 26 or higher; with 24 the camera preview stayed black. The CI
  emulator run (ADR 0040) found it.
- Upload processing costs one extra encode when a look is set (veryfast,
  CRF 16), plus the bilateral filter when smoothing is on.
- The recorded original in object storage stays without the look, so a
  moderator or an appeal can still see the plain picture.

## Open questions

- OQ-CL1 (answered 2026-12-12: build face slimming): the server's pico
  detector finds upright faces only, so a strongly tilted head is slimmed
  on the phone but may not be on the server. A rotated search (pico
  supports it) is the next step if testers see it.
- OQ-CL2: animated or AR effects (stickers that follow a face, background
  replacement) need segmentation models; out of scope for now.
