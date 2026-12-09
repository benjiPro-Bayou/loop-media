// Small display helpers shared by the mobile screens.
import { mockHandle } from "./mock";

/** Short label for a creator until profiles are in the API (S6). */
export function creatorLabel(id: string): string {
  return mockHandle(id) ?? `creator-${id.slice(0, 6)}`;
}

export function initials(name: string): string {
  const parts = name.replace(/[^\p{L}\p{N} ]/gu, " ").trim().split(/\s+/);
  return ((parts[0]?.[0] ?? "") + (parts[1]?.[0] ?? parts[0]?.[1] ?? "")).toUpperCase();
}

export function timeAgo(iso: string, now = Date.now()): string {
  const s = Math.max(0, Math.round((now - Date.parse(iso)) / 1000));
  if (s < 60) return "now";
  const m = Math.round(s / 60);
  if (m < 60) return `${m}m ago`;
  const h = Math.round(m / 60);
  if (h < 24) return `${h}h ago`;
  const d = Math.round(h / 24);
  if (d < 7) return `${d}d ago`;
  return new Date(iso).toLocaleDateString();
}

/** Splits a caption into text and #hashtag parts. */
export function captionParts(text: string): { text: string; tag: boolean }[] {
  return text
    .split(/(#[\p{L}\p{N}_]+)/u)
    .filter(Boolean)
    .map((t) => ({ text: t, tag: t.startsWith("#") }));
}
