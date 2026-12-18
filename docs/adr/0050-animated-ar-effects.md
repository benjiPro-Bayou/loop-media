# ADR 0050: Animated effects and AR masks

- Status: Accepted
- Date: 2026-12-18
- Builds on: ADR 0039 (camera looks), ADR 0040 (phone LIVE with the look), ADR 0049 (iPhone LIVE)

## Context

The camera look (ADR 0039) had six still effects and face slimming. Doc
section 5.2 lists "Animated and AR effects" as not built: effects that move
over time and masks that follow the face. Whatever the creator sees in the
preview must be what viewers see, both in posted videos (the media worker
bakes the look) and in a LIVE from the phone (the encoder runs the look
shader).

## Decision

1. **Three animated effects** join the catalogue (`looks.json`, shared
   byte for byte by the phone and the media worker): `snow` (Snowfall),
   `hearts` (Floating hearts) and `sparkle` (Sparkles), marked
   `"animated": true`.
2. **Four AR masks** in a new `masks` list: `glasses`, `crown`, `cat`
   (Cat ears) and `blush`. A look has at most one mask (`Look.mask`,
   `CameraLook.mask` in the API) next to its one effect.
3. **Drawn with maths, not images or random numbers.** Particles sit at
   R2 golden-ratio positions with per-particle sizes and speeds from
   `fract(k²·φ)`, and move with the video's time in seconds. Masks are
   simple shapes in face units (u across, v from eyes to chin, in face
   widths), placed with the same face tracking as slimming (centre,
   width, eyes-to-chin direction), for up to two faces.
4. **One formula, three places:**
   - Phone preview and LIVE encoder: `decorate()` in `LOOK_SKSL`
     (`lookShader.ts`), translated to GLSL for Android and iPhone LIVE.
     It runs last, on the finished colour, in display pixels; a new
     `mask` uniform is declared last.
   - Media worker: `backend/internal/media/decorate.go`, run after the
     FFmpeg look (and slimming) on raw frames, finding faces every
     third frame when a mask needs them. `t` is the frame number over
     the frame rate.
   - `testdata/decor.json` holds what Go draws for each effect and mask;
     the phone's `npm test` renders the same cases with CanvasKit and
     fails if they differ (and the Go test fails if Go drifts from the
     fixture). The GLSL test checks masks against SkSL.
5. **Face tracking turns on for masks too.** `lookParams().faces` is set
   for slimming or a mask; the camera then reads YUV frames for ML Kit,
   and `liveLook()` asks the Android encoder to track faces.
6. **UI:** the look panel gains an **AR** tab; animated effects carry a
   small dot and say "animated" to screen readers.

## Consequences

- Posted videos with an animated effect or mask take one more decode and
  encode pass in the media worker (CRF 16, like slimming).
- The preview's time is the wall clock, the server's is the video's own
  time, so particles are in the same places only frame for frame within
  a clip, not at the same moment as recording started. Viewers see the
  server's version.
- iPhone LIVE has no face tracking yet (ADR 0049, OQ-IL2): animated
  effects stream, masks do not until that lands.

## Open questions

- OQ-AR1: Image-based stickers and 3D masks (needs face landmarks and a
  mesh, ML Kit face mesh on Android, Vision on iPhone) are out of scope;
  confirm whether they are wanted for release 3.
- OQ-AR2: Seasonal effects (for example for Ethiopian holidays) could be
  catalogue entries; who curates them?
