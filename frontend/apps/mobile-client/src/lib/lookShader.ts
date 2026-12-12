import { EFFECT_INDEX, cleanLook, lookColour, smoothSigmaR, type Look } from "./look";

// The live look shader (SkSL, ADR 0039). One pass does what the media
// worker's FFmpeg chain does, in the same order: geometry effects (mirror,
// pixelate, RGB split), edge-preserving smoothing (bilateral, like FFmpeg
// `bilateral`), the colour transform (FFmpeg applies it as a 3D LUT), then
// vignette (FFmpeg `vignette` formula), grain or glow. Coordinates are in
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

float3 tap(float2 p) { return src.eval(clamp(p, float2(0.5), size - 0.5)).rgb; }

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
}

export function lookParams(l: Look): LookParams {
  const c = cleanLook(l);
  const a = lookColour(c);
  const rows: number[] = [];
  for (let i = 0; i < 3; i++) rows.push(a.m[i * 3]!, a.m[i * 3 + 1]!, a.m[i * 3 + 2]!, a.o[i]!);
  const s = c.smooth ?? 0;
  const neutral = !s && (c.effect === undefined) && rows.every((v, i) => Math.abs(v - [1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0][i]!) < 1e-6);
  return { neutral, radiusK: s ? (1 + 2 * s) / 360 : 0, sigR: smoothSigmaR(s), rows, effect: c.effect ? EFFECT_INDEX[c.effect]! : 0 };
}

/**
 * Uniforms in declaration order for an image of w×h whose display x runs
 * along (ax, ay). Runs on the camera's worklet thread too.
 */
export function lookUniforms(p: LookParams, w: number, h: number, ax: number, ay: number, time: number): number[] {
  "worklet";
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
  ];
}
