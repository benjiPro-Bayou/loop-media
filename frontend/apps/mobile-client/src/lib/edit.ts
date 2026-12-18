import type { Schemas } from "@loop/api-client";

// The Edit screen's changes (ADR 0046): trim, camera speed, a voice
// effect, text, stickers and timed captions, plus the duration and
// background of photo and text posts. The phone previews text, stickers
// and captions over the clip and plays it at the chosen speed; the media
// worker bakes everything into the published video. The catalogues here
// match backend/internal/media/edit.go.
export type Edit = Schemas["VideoEdit"];
export type EditText = Schemas["EditText"];
export type StickerKind = Schemas["EditSticker"]["kind"];
export type Voice = NonNullable<Edit["voice"]>;
export type Background = NonNullable<Edit["background"]>;

export const SPEEDS = [0.5, 1, 2, 3] as const;

export const STICKERS: Record<StickerKind, { label: string; fg: string; bg: string }> = {
  wow: { label: "WOW!", fg: "#0F0E0D", bg: "#C9F25D" },
  lol: { label: "LOL", fg: "#0F0E0D", bg: "#FFD84D" },
  omg: { label: "OMG", fg: "#FFFFFF", bg: "#FF6367" },
  love: { label: "LOVE IT", fg: "#FFFFFF", bg: "#FF4F8B" },
  yum: { label: "YUM", fg: "#0F0E0D", bg: "#FFB648" },
  new: { label: "NEW", fg: "#0F0E0D", bg: "#F4F2EE" },
  hot: { label: "HOT", fg: "#FFFFFF", bg: "#FF5A1F" },
  follow: { label: "FOLLOW FOR MORE", fg: "#0F0E0D", bg: "#C9F25D" },
};

export const VOICES: { id: Voice; label: string }[] = [
  { id: "chipmunk", label: "Chipmunk" },
  { id: "deep", label: "Deep" },
  { id: "robot", label: "Robot" },
  { id: "echo", label: "Echo" },
  { id: "megaphone", label: "Megaphone" },
];

export const BACKGROUNDS: Record<Background, { bg: string; fg: string }> = {
  night: { bg: "#1F1E1C", fg: "#F4F2EE" },
  lime: { bg: "#C9F25D", fg: "#0F0E0D" },
  coral: { bg: "#FF6367", fg: "#0F0E0D" },
  sky: { bg: "#4DA3FF", fg: "#0F0E0D" },
  sand: { bg: "#F4F2EE", fg: "#0F0E0D" },
  violet: { bg: "#8B5CF6", fg: "#F4F2EE" },
};

export const TEXT_COLOURS = ["#FFFFFF", "#0F0E0D", "#C9F25D", "#FF6367", "#FFD84D", "#4DA3FF"] as const;

/** The edit as sent with the upload: empty parts left out; undefined when nothing was changed. */
export function editForUpload(e: Edit): Edit | undefined {
  const out: Edit = {};
  if (e.speed && e.speed !== 1) out.speed = e.speed;
  if (e.trim_start_ms) out.trim_start_ms = e.trim_start_ms;
  if (e.trim_end_ms && e.trim_end_ms > (e.trim_start_ms ?? 0)) out.trim_end_ms = e.trim_end_ms;
  if (e.voice) out.voice = e.voice;
  if (e.texts?.length) out.texts = e.texts.slice(0, 10);
  if (e.stickers?.length) out.stickers = e.stickers.slice(0, 10);
  if (e.captions?.length) out.captions = e.captions.filter((c) => c.text.trim() && c.end_ms > c.start_ms).slice(0, 50);
  if (e.duration_ms) out.duration_ms = e.duration_ms;
  if (e.background) out.background = e.background;
  return Object.keys(out).length ? out : undefined;
}

/** Short summary for the Post screen ("2x, Robot, 2 texts"). */
export function describeEdit(e: Edit): string {
  const parts: string[] = [];
  if (e.speed && e.speed !== 1) parts.push(`${e.speed}x`);
  if (e.trim_start_ms || e.trim_end_ms) parts.push("Trimmed");
  if (e.voice) parts.push(VOICES.find((v) => v.id === e.voice)?.label ?? e.voice);
  const n = (k: number, w: string) => k && parts.push(`${k} ${w}${k === 1 ? "" : "s"}`);
  n(e.texts?.length ?? 0, "text");
  n(e.stickers?.length ?? 0, "sticker");
  n(e.captions?.length ?? 0, "caption");
  return parts.join(", ");
}

/** Whether a timed item shows at t ms. */
export function showsAt(item: { start_ms?: number; end_ms?: number }, t: number): boolean {
  if (!item.start_ms && !item.end_ms) return true;
  return t >= (item.start_ms ?? 0) && (!item.end_ms || t <= item.end_ms);
}
