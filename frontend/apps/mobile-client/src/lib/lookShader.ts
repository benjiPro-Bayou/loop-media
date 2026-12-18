import { EFFECT_INDEX, MASK_INDEX, cleanLook, lookColour, smoothSigmaR, type Look } from "./look";

// The live look shader (SkSL, ADR 0039). One pass does what the media
// worker's FFmpeg chain does, in the same order: geometry effects (mirror,
// pixelate, RGB split), edge-preserving smoothing (bilateral, like FFmpeg
// `bilateral`), the colour transform (FFmpeg applies it as a 3D LUT), then
// vignette (FFmpeg `vignette` formula), grain or glow. Face slimming
// warps every sample first (the server warps frames in Go before FFmpeg).
// Animated effects and AR masks are drawn last, on the finished colour
// (decorate(), the same maths as backend/internal/media/decorate.go).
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
uniform float mask;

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

// Animated effects and AR masks (ADR 0050), in display pixels, drawn on
// the finished colour. Particles sit at golden-ratio (R2) positions (no random
// numbers), number for number as backend/internal/media/decorate.go.
float3 mixA(float3 c, float3 to, float a) { return a <= 0.0 ? c : c + (to - c) * a; }

float heartA(float u, float v) {
  float w = v + 0.25;
  float a = u * u + w * w - 1.0;
  float f = a * a * a - u * u * w * w * w;
  return 1.0 - smoothstep(-0.02, 0.02, f);
}

float sparkA(float2 d) {
  if (abs(d.x) > 3.0 || abs(d.y) > 3.0) { return 0.0; }
  return exp(-dot(d, d) * 8.0) + 0.7 * exp(-d.x * d.x * 200.0 - d.y * d.y * 2.0) + 0.7 * exp(-d.y * d.y * 200.0 - d.x * d.x * 2.0);
}

// u across the face and v from eyes to chin, in face widths.
float3 maskAt(float3 c, float u, float v) {
  if (mask == 1.0) {
    for (int i = 0; i < 2; i++) {
      float s = float(i * 2 - 1);
      float d = length(float2(u - s * 0.21, v + 0.08));
      if (d < 0.12) { c = mixA(c, float3(0.05, 0.05, 0.08), 0.35); }
      c = mixA(c, float3(0.08, 0.08, 0.1), 1.0 - smoothstep(0.012, 0.022, abs(d - 0.12)));
    }
    if (abs(v + 0.1) < 0.015 && abs(u) < 0.09) { c = float3(0.08, 0.08, 0.1); }
  } else if (mask == 2.0) {
    float3 gold = float3(1.0, 0.78, 0.2);
    if (abs(u) < 0.36 && v >= -0.78 && v <= -0.66) { c = gold; }
    for (int i = 0; i < 3; i++) {
      float k = float(i - 1);
      if (v <= -0.78 && v >= -0.98 && abs(u - k * 0.24) <= 0.1 * (v + 0.98) / 0.2) { c = gold; }
    }
    if (length(float2(u, v + 0.72)) < 0.03) { c = float3(0.85, 0.1, 0.2); }
  } else if (mask == 3.0) {
    for (int i = 0; i < 2; i++) {
      float s = float(i * 2 - 1);
      if (v >= -0.98 && v <= -0.62 && abs(u - s * 0.33) <= 0.17 * (v + 0.98) / 0.36) {
        c = float3(0.25, 0.2, 0.18);
        if (v >= -0.9 && abs(u - s * 0.33) <= 0.09 * (v + 0.9) / 0.28) { c = float3(1.0, 0.6, 0.7); }
      }
    }
    float nu = u / 0.05;
    float nv = (v - 0.12) / 0.035;
    if (nu * nu + nv * nv < 1.0) { c = float3(0.95, 0.45, 0.55); }
  } else if (mask == 4.0) {
    for (int i = 0; i < 2; i++) {
      float s = float(i * 2 - 1);
      float du = (u - s * 0.27) / 0.11;
      float dv = (v - 0.12) / 0.07;
      c = mixA(c, float3(1.0, 0.45, 0.5), 0.4 * exp(-(du * du + dv * dv) * 1.5));
    }
  }
  return c;
}

float3 maskFace(float3 c, float2 q, float4 f, float2 dn) {
  if (f.w < 0.5 || f.z < 4.0) { return c; }
  float2 r = q - f.xy;
  if (abs(r.x) > 1.25 * f.z || abs(r.y) > 1.25 * f.z) { return c; }
  float2 a = float2(-dn.y, dn.x);
  return maskAt(c, dot(r, a) / f.z, dot(r, dn) / f.z);
}

float3 decorate(float3 c, float2 xy) {
  if (effect < 7.0 && mask <= 0.0) { return c; }
  float2 q = float2(dot(tm0.xy, xy) + tm0.z, dot(tm1.xy, xy) + tm1.z);
  float2 dsz = abs(axis.x) > 0.5 ? size : size.yx;
  float m = min(dsz.x, dsz.y);
  if (effect == 7.0) {
    for (int k = 1; k <= 40; k++) {
      float fk = float(k);
      float kk = fk * fk;
      float r = m * (0.004 + 0.006 * fract(kk * 0.3819660113));
      float x = fract(0.5 + fk * 0.7548776662) * dsz.x + 0.02 * m * sin(6.2831853 * (time * 0.25 + fract(kk * 0.5698402910)));
      float y = fract(fract(0.5 + fk * 0.5698402910) + time * (0.05 + 0.05 * fract(kk * 0.6180339887))) * (dsz.y + 2.0 * r) - r;
      c = mixA(c, float3(1.0), (1.0 - smoothstep(r * 0.5, r, length(q - float2(x, y)))) * 0.9);
    }
  } else if (effect == 8.0) {
    for (int k = 1; k <= 12; k++) {
      float fk = float(k);
      float kk = fk * fk;
      float r = m * (0.03 + 0.02 * fract(kk * 0.3819660113));
      float prog = fract(fract(0.5 + fk * 0.5698402910) + time * (0.08 + 0.06 * fract(kk * 0.6180339887)));
      float y = dsz.y + r - prog * (dsz.y + 2.0 * r);
      float x = fract(0.5 + fk * 0.7548776662) * dsz.x + 0.04 * m * sin(6.2831853 * (time * 0.3 + fract(kk * 0.7548776662)));
      float alpha = 0.9 * (1.0 - smoothstep(0.7, 1.0, prog));
      float2 d = q - float2(x, y);
      if (abs(d.x) <= 1.6 * r && abs(d.y) <= 1.6 * r) {
        c = mixA(c, float3(1.0, 0.36, 0.55), alpha * heartA(d.x / r, -d.y / r));
      }
    }
  } else if (effect == 9.0) {
    for (int k = 1; k <= 18; k++) {
      float fk = float(k);
      float kk = fk * fk;
      float2 at = float2(fract(0.5 + fk * 0.7548776662) * dsz.x, fract(0.5 + fk * 0.5698402910) * dsz.y);
      float r = m * (0.02 + 0.02 * fract(kk * 0.3819660113));
      float b = pow(max(0.0, sin(6.2831853 * (time * (0.4 + 0.6 * fract(kk * 0.6180339887)) + fract(kk * 0.5698402910)))), 4.0);
      if (b > 0.0) {
        float s = b * sparkA((q - at) / r);
        c = min(c + s * float3(1.0, 0.95, 0.8), 1.0);
      }
    }
  }
  if (mask > 0.0) {
    c = maskFace(c, q, face0, down0);
    c = maskFace(c, q, face1, down1);
  }
  return c;
}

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
  c = decorate(c, xy);
  return half4(half3(c), 1.0);
}
`;

// decorate() draws effect numbers from here on (snow, hearts, sparkle).
const ANIMATED_EFFECT = 7;

/** Size-independent shader parameters, computed once per look change. */
export interface LookParams {
  neutral: boolean;
  radiusK: number; // smoothing radius per pixel of the long side
  sigR: number;
  rows: number[]; // r0, r1, r2 (12 numbers)
  effect: number;
  slim: number;
  mask: number;
  /** Faces are needed: slimming or an AR mask. */
  faces: boolean;
}

export function lookParams(l: Look): LookParams {
  const c = cleanLook(l);
  const a = lookColour(c);
  const rows: number[] = [];
  for (let i = 0; i < 3; i++) rows.push(a.m[i * 3]!, a.m[i * 3 + 1]!, a.m[i * 3 + 2]!, a.o[i]!);
  const s = c.smooth ?? 0;
  const neutral = !s && !c.slim && !c.mask && (c.effect === undefined) && rows.every((v, i) => Math.abs(v - [1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0][i]!) < 1e-6);
  return { neutral, radiusK: s ? (1 + 2 * s) / 360 : 0, sigR: smoothSigmaR(s), rows, effect: c.effect ? EFFECT_INDEX[c.effect]! : 0, slim: c.slim ?? 0, mask: c.mask ? MASK_INDEX[c.mask]! : 0, faces: !!c.slim || !!c.mask };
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
    p.mask,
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

/**
 * LOOK_GLSL without animated effects and masks: decorate() returns the
 * colour unchanged. Software GPUs (the CI emulator's SwiftShader) run every
 * branch of a fragment shader, so the particle loops would cost every look
 * even when unused; looks without them get this lighter shader.
 */
export const LOOK_GLSL_PLAIN = (() => {
  const start = LOOK_GLSL.indexOf("vec3 decorate(vec3 c, vec2 xy) {");
  const end = LOOK_GLSL.indexOf("\nvec4 lookMain(", start);
  if (start < 0 || end < 0) throw new Error("lookShader: decorate() not found in LOOK_GLSL");
  return LOOK_GLSL.slice(0, start) + "vec3 decorate(vec3 c, vec2 xy) { return c; }\n" + LOOK_GLSL.slice(end);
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
    glsl: p.effect >= ANIMATED_EFFECT || p.mask > 0 ? LOOK_GLSL : LOOK_GLSL_PLAIN,
    names: LOOK_UNIFORMS.map((u) => u.name),
    sizes: LOOK_UNIFORMS.map((u) => u.size),
    values: lookUniforms(p, LIVE_SIZE.width, LIVE_SIZE.height, 1, 0, 0),
    // The encoder tracks faces for slimming and for AR masks alike.
    slim: p.faces,
  };
}
