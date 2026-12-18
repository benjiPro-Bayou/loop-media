import catalogue from "./looks.json";

// Camera looks (ADR 0039): one colour filter with a strength, beauty
// (skin smoothing, brightening, face slimming), one effect (some of them
// animated) and one AR mask (ADR 0050). The phone previews the
// look live with a Skia shader (lookShader.ts); the upload carries it and
// the media worker bakes the same look into every rendition with FFmpeg.
// looks.json is shared byte-for-byte with backend/internal/media, and the
// colour maths below mirrors backend/internal/media/look.go.

export interface Look {
  filter?: string;
  strength?: number;
  smooth?: number;
  brighten?: number;
  slim?: number;
  effect?: string;
  mask?: string;
}

type Op = [string, ...number[]];
export interface FilterDef {
  id: string;
  name: string;
  swatch: string;
  ops: Op[];
}
export interface EffectDef {
  id: string;
  name: string;
  animated?: boolean;
}
export interface MaskDef {
  id: string;
  name: string;
}

export const FILTERS = catalogue.filters as FilterDef[];
export const EFFECTS = catalogue.effects as EffectDef[];
export const EFFECT_INDEX: Record<string, number> = Object.fromEntries(EFFECTS.map((e, i) => [e.id, i + 1]));
// AR masks (ADR 0050) follow the faces the camera finds.
export const MASKS = catalogue.masks as MaskDef[];
export const MASK_INDEX: Record<string, number> = Object.fromEntries(MASKS.map((m, i) => [m.id, i + 1]));

const clamp01 = (v: number | undefined) => (v === undefined || Number.isNaN(v) ? 0 : Math.min(1, Math.max(0, v)));

/** Drops unknown ids and clamps numbers, as the server does. */
export function cleanLook(l: Look): Look {
  const out: Look = {};
  if (l.filter && FILTERS.some((f) => f.id === l.filter)) {
    out.filter = l.filter;
    out.strength = l.strength === undefined ? 1 : clamp01(l.strength);
  }
  const smooth = clamp01(l.smooth);
  const brighten = clamp01(l.brighten);
  const slim = clamp01(l.slim);
  if (smooth) out.smooth = smooth;
  if (brighten) out.brighten = brighten;
  if (slim) out.slim = slim;
  if (l.effect && EFFECT_INDEX[l.effect]) out.effect = l.effect;
  if (l.mask && MASK_INDEX[l.mask]) out.mask = l.mask;
  return out;
}

export function isNeutral(l: Look): boolean {
  const c = cleanLook(l);
  return (!c.filter || c.strength === 0) && !c.smooth && !c.brighten && !c.slim && !c.effect && !c.mask;
}

/** The look as the upload API takes it, or undefined for none. */
export function lookForUpload(l: Look): Look | undefined {
  return isNeutral(l) ? undefined : cleanLook(l);
}

/** Short text such as "Golden 80% · Smooth · Vignette". */
export function describeLook(l: Look): string {
  const c = cleanLook(l);
  const parts: string[] = [];
  if (c.filter) parts.push(`${FILTERS.find((f) => f.id === c.filter)!.name}${c.strength !== 1 ? ` ${Math.round((c.strength ?? 1) * 100)}%` : ""}`);
  if (c.smooth || c.brighten || c.slim) parts.push("Beauty");
  if (c.effect) parts.push(EFFECTS.find((e) => e.id === c.effect)!.name);
  if (c.mask) parts.push(MASKS.find((m) => m.id === c.mask)!.name);
  return parts.join(" · ");
}

// Colour transform out = M·rgb + O on 0..1 values, row-major M.
export interface Affine {
  m: number[]; // 9
  o: number[]; // 3
}
const identity = (): Affine => ({ m: [1, 0, 0, 0, 1, 0, 0, 0, 1], o: [0, 0, 0] });
const LUMA = [0.2126, 0.7152, 0.0722];

/** b applied after a. */
function then(a: Affine, b: Affine): Affine {
  const out: Affine = { m: Array(9).fill(0), o: [0, 0, 0] };
  for (let i = 0; i < 3; i++) {
    for (let j = 0; j < 3; j++) for (let k = 0; k < 3; k++) out.m[i * 3 + j]! += b.m[i * 3 + k]! * a.m[k * 3 + j]!;
    out.o[i] = b.o[i]!;
    for (let k = 0; k < 3; k++) out.o[i]! += b.m[i * 3 + k]! * a.o[k]!;
  }
  return out;
}

function opAffine([name, ...n]: Op): Affine {
  const a = identity();
  const v = (i: number) => n[i] ?? 0;
  switch (name) {
    case "saturate":
      for (let i = 0; i < 3; i++) for (let j = 0; j < 3; j++) a.m[i * 3 + j] = (1 - v(0)) * LUMA[j]! + (i === j ? v(0) : 0);
      break;
    case "contrast":
      for (let i = 0; i < 3; i++) {
        a.m[i * 4] = v(0);
        a.o[i] = (1 - v(0)) * 0.5;
      }
      break;
    case "brightness":
      a.o = [v(0), v(0), v(0)];
      break;
    case "channels":
      for (let i = 0; i < 3; i++) a.m[i * 4] = v(i);
      break;
    case "mix":
      for (let i = 0; i < 9; i++) a.m[i] = v(i);
      break;
    case "sepia": {
      const sep = [0.393, 0.769, 0.189, 0.349, 0.686, 0.168, 0.272, 0.534, 0.131];
      for (let i = 0; i < 9; i++) a.m[i] = (1 - v(0)) * a.m[i]! + v(0) * sep[i]!;
      break;
    }
  }
  return a;
}

/** The whole colour transform: filter mixed by strength, then brightening. */
export function lookColour(l: Look): Affine {
  const c = cleanLook(l);
  let out = identity();
  if (c.filter) {
    const f = FILTERS.find((x) => x.id === c.filter)!.ops.reduce((acc, op) => then(acc, opAffine(op)), identity());
    const s = c.strength ?? 1;
    const id = identity();
    out = { m: id.m.map((x, i) => x + s * (f.m[i]! - x)), o: f.o.map((x) => s * x) };
  }
  if (c.brighten) {
    const k = 0.15 * c.brighten;
    out = then(out, { m: [1 - k, 0, 0, 0, 1 - k, 0, 0, 0, 1 - k], o: [k, k, k] });
  }
  return out;
}

// Geometry shared with backend/internal/media/look.go, in pixels of the
// displayed frame.
export const smoothRadius = (maxDim: number, s: number) => (maxDim / 360) * (1 + 2 * s);
export const smoothSigmaR = (s: number) => 0.04 + 0.1 * s;
export const chromaShift = (w: number) => Math.max(2, Math.round(w * 0.006));
export const pixelBlock = (maxDim: number) => Math.max(4, Math.round(maxDim / 72));
export const glowSigma = (maxDim: number) => maxDim / 120;

// Face slimming geometry, shared with backend/internal/media/face/slim.go:
// an ellipse of radius 0.75 face widths centred 0.15 below the face
// centre, strongest at the jaw, pulling the cheeks towards the middle.
export const SLIM_RADIUS = 0.75;
export const SLIM_CENTRE = 0.15;
export const SLIM_GAIN = 0.3;
