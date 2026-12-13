import { EFFECT_INDEX, cleanLook, lookColour, smoothSigmaR, type Look } from "./look";

// The live look shader (SkSL, ADR 0039). One pass does what the media
// worker's FFmpeg chain does, in the same order: geometry effects (mirror,
// pixelate, RGB split), edge-preserving smoothing (bilateral, like FFmpeg
// `bilateral`), the colour transform (FFmpeg applies it as a 3D LUT), then
// vignette (FFmpeg `vignette` formula), grain or glow. Face slimming
// warps every sample first (the server warps frames in Go before FFmpeg).
// Coordinates are in
// pixels of the source image; `axis` is the display's x direction in it,
// because camera frames arrive rotated.
export const LOOK_SKSL = `
uniform shader src;
uniform float2 size;
uniform float2 axis;
uniform float radius;
uniform float sigR;
uniform float4 r0;
uniform float4 r1;
uniform float4 r2;
uniform float effect;
uniform float time;
uniform float shift;
uniform float block;
uniform float glowR;
uniform float slim;
uniform float3 tm0;
uniform float3 tm1;
uniform float3 ti0;
uniform float3 ti1;
uniform float4 face0;
uniform float2 down0;
uniform float4 face1;
uniform float2 down1;

// Face slimming, in display pixels (q): face.xy centre, face.z width,
// face.w 1 when present, dn the eyes-to-chin direction. Same maths as
// backend/internal/media/face/slim.go.
float2 slimFace(float2 q, float4 f, float2 dn) {
  if (f.w < 0.5 || f.z < 4.0) { return q; }
  float2 a = float2(-dn.y, dn.x);
  float2 r = q - f.xy;
  float across = dot(r, a);
  float u = across / f.z;
  float v = dot(r, dn) / f.z;
  float du = u / 0.75;
  float dv = (v - 0.15) / 0.75;
  float e = du * du + dv * dv;
  if (e >= 1.0) { return q; }
  float w = (1.0 - e) * (1.0 - e) * smoothstep(-0.25, 0.3, v) * 0.3 * slim;
  return q + a * across * w;
}

// Every sample goes through the slimming warp first, so the other steps
// see the slimmed picture, as on the server.
float2 warp(float2 p) {
  if (slim <= 0.0) { return p; }
  float2 q = float2(dot(tm0.xy, p) + tm0.z, dot(tm1.xy, p) + tm1.z);
  float2 q1 = slimFace(q, face1, down1);
  if (q1.x == q.x && q1.y == q.y) { q1 = slimFace(q, face0, down0); }
  return float2(dot(ti0.xy, q1) + ti0.z, dot(ti1.xy, q1) + ti1.z);
}

float3 tap(float2 p) { return src.eval(clamp(warp(p), float2(0.5), size - 0.5)).rgb; }

float3 smoothed(float2 p) {
  float3 c = tap(p);
  if (radius <= 0.0) { return c; }
  float3 acc = c;
  float wsum = 1.0;
  for (int ring = 1; ring <= 2; ring++) {
    float rr = radius * float(ring) * 0.5;
    float ws = exp(-float(ring * ring) * 0.5);
    for (int i = 0; i < 8; i++) {
      float a = float(i) * 0.785398 + float(ring) * 0.392699;
      float3 s = tap(p + float2(cos(a), sin(a)) * rr);
      float3 d = s - c;
      float w = ws * exp(-dot(d, d) / (2.0 * sigR * sigR));
      acc += s * w;
      wsum += w;
    }
  }
  return acc / wsum;
}

float3 grade(float3 c) {
  return clamp(float3(dot(r0.xyz, c) + r0.w, dot(r1.xyz, c) + r1.w, dot(r2.xyz, c) + r2.w), 0.0, 1.0);
}

float hash(float2 p) { return fract(sin(dot(p, float2(12.9898, 78.233))) * 43758.5453); }

half4 main(float2 xy) {
  float2 p = xy;
  float t = dot(p, axis);
  float len = abs(dot(size, axis));
  if (effect == 4.0 && t > len * 0.5) { p += axis * (len - 2.0 * t); }
  float3 c;
  if (effect == 5.0) {
    float2 b0 = floor(p / block) * block;
    float3 sum = float3(0.0);
    for (int i = 0; i < 4; i++) {
      for (int j = 0; j < 4; j++) {
        sum += tap(b0 + (float2(float(i), float(j)) + 0.5) * block * 0.25);
      }
    }
    c = grade(sum / 16.0);
  } else {
    c = grade(smoothed(p));
  }
  if (effect == 3.0) {
    c.r = grade(tap(p + axis * shift)).r;
    c.b = grade(tap(p - axis * shift)).b;
  } else if (effect == 1.0) {
    float d = length(xy - size * 0.5) / length(size * 0.5);
    float k = cos(0.6283185 * d);
    c *= k * k * k * k;
  } else if (effect == 2.0) {
    float3 n = float3(hash(xy + time), hash(xy + time + 17.0), hash(xy + time + 41.0)) - 0.5;
    c = clamp(c + n * 0.11, 0.0, 1.0);
  } else if (effect == 6.0) {
    // Gaussian of sigma glowR, sampled at the centre and rings at 1 and 2 sigma.
    float3 b = c;
    float wsum = 1.0;
    for (int i = 0; i < 8; i++) {
      float a = float(i) * 0.785398;
      b += grade(tap(p + float2(cos(a), sin(a)) * glowR)) * 0.6065;
    }
    for (int i = 0; i < 12; i++) {
      float a = float(i) * 0.5235988 + 0.2618;
      b += grade(tap(p + float2(cos(a), sin(a)) * glowR * 2.0)) * 0.1353;
    }
    wsum += 8.0 * 0.6065 + 12.0 * 0.1353;
    b /= wsum;
    c = 1.0 - (1.0 - c) * (1.0 - b * 0.45);
  }
  return half4(half3(c), 1.0);
}
`;

/** Size-independent shader parameters, computed once per look change. */
export interface LookParams {
  neutral: boolean;
  radiusK: number; // smoothing radius per pixel of the long side
  sigR: number;
  rows: number[]; // r0, r1, r2 (12 numbers)
  effect: number;
  slim: number;
}

export function lookParams(l: Look): LookParams {
  const c = cleanLook(l);
  const a = lookColour(c);
  const rows: number[] = [];
  for (let i = 0; i < 3; i++) rows.push(a.m[i * 3]!, a.m[i * 3 + 1]!, a.m[i * 3 + 2]!, a.o[i]!);
  const s = c.smooth ?? 0;
  const neutral = !s && !c.slim && (c.effect === undefined) && rows.every((v, i) => Math.abs(v - [1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0][i]!) < 1e-6);
  return { neutral, radiusK: s ? (1 + 2 * s) / 360 : 0, sigR: smoothSigmaR(s), rows, effect: c.effect ? EFFECT_INDEX[c.effect]! : 0, slim: c.slim ?? 0 };
}

/**
 * Uniforms in declaration order for an image of w×h whose display x runs
 * along (ax, ay). `toDisplay` maps image pixels to display pixels
 * ([a, b, c, d, e, f]: X = a·x + b·y + c, Y = d·x + e·y + f) and `faces`
 * holds up to two faces in display pixels as [cx, cy, width, downX,
 * downY] each. Runs on the camera's worklet thread too.
 */
export function lookUniforms(p: LookParams, w: number, h: number, ax: number, ay: number, time: number, toDisplay?: number[], faces: number[] = []): number[] {
  "worklet";
  // No module constants here: a worklet only sees what it closes over.
  const [a, b, c, d, e, f] = (toDisplay ?? [1, 0, 0, 0, 1, 0]) as [number, number, number, number, number, number];
  const det = a * e - b * d || 1;
  const inv = [e / det, -b / det, (b * f - c * e) / det, -d / det, a / det, (c * d - a * f) / det];
  const face = (i: number) => {
    const o = i * 5;
    return faces.length >= o + 5 ? [faces[o]!, faces[o + 1]!, faces[o + 2]!, 1, faces[o + 3]!, faces[o + 4]!] : [0, 0, 0, 0, 0, 1];
  };
  const f0 = face(0);
  const f1 = face(1);
  const maxDim = Math.max(w, h);
  const displayW = ax !== 0 ? w : h;
  return [
    w, h, ax, ay,
    p.radiusK * maxDim, p.sigR,
    ...p.rows,
    p.effect, time % 1000,
    Math.max(2, Math.round(displayW * 0.006)),
    Math.max(4, Math.round(maxDim / 72)),
    maxDim / 120,
    p.slim,
    a, b, c, d, e, f,
    ...inv,
    f0[0]!, f0[1]!, f0[2]!, f0[3]!, f0[4]!, f0[5]!,
    f1[0]!, f1[1]!, f1[2]!, f1[3]!, f1[4]!, f1[5]!,
  ];
}

/**
 * The same shader in GLSL ES 1.0 for the phone's LIVE encoder
 * (modules/loop-live, ADR 0020 phase 2), translated from LOOK_SKSL so the
 * two never drift. The source is a 2D texture of the upright picture;
 * lookEval() turns SkSL's top-left pixel coordinates into texture
 * coordinates and main() passes the fragment's top-left pixel centre.
 */
export const LOOK_GLSL = (() => {
  const body = LOOK_SKSL.replace("uniform shader src;", "uniform sampler2D src;")
    .replace(/\b(?:float|half)([234])\b/g, "vec$1")
    .replace(/\bhalf\b/g, "float")
    .replace(/\bsrc\.eval\(/g, "lookEval(")
    .replace("vec4 main(vec2 xy)", "vec4 lookMain(vec2 xy)");
  const last = body.lastIndexOf("uniform ");
  const cut = body.indexOf("\n", last) + 1;
  return (
    "precision highp float;\n" +
    body.slice(0, cut) +
    "\nvec4 lookEval(vec2 p) { return texture2D(src, vec2(p.x / size.x, 1.0 - p.y / size.y)); }\n" +
    body.slice(cut) +
    "\nvoid main() { gl_FragColor = lookMain(vec2(gl_FragCoord.x, size.y - gl_FragCoord.y)); }\n"
  );
})();

/** The shader's float uniforms in declaration order (lookUniforms() order). */
export const LOOK_UNIFORMS: { name: string; size: number }[] = [...LOOK_SKSL.matchAll(/^uniform float([234]?) (\w+);/gm)].map((m) => ({ name: m[2]!, size: Number(m[1] || 1) }));

/** The LIVE encoder's picture size (modules/loop-live LivePipeline). */
export const LIVE_SIZE = { width: 720, height: 1280 };

/**
 * A look for the LIVE encoder: GLSL plus every uniform for its upright
 * 720×1280 picture. The encoder fills in time and the faces it tracks.
 * A neutral look sends no shader, so frames skip the pass.
 */
export function liveLook(l: Look): { glsl: string; names: string[]; sizes: number[]; values: number[]; slim: boolean } {
  const p = lookParams(l);
  if (p.neutral) return { glsl: "", names: [], sizes: [], values: [], slim: false };
  return {
    glsl: LOOK_GLSL,
    names: LOOK_UNIFORMS.map((u) => u.name),
    sizes: LOOK_UNIFORMS.map((u) => u.size),
    values: lookUniforms(p, LIVE_SIZE.width, LIVE_SIZE.height, 1, 0, 0),
    slim: p.slim > 0,
  };
}
