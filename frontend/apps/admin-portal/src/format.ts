import type { Schemas } from "@loop/api-client";

export type ModReport = Schemas["ModerationReport"];

export const STATUS_LABEL: Record<ModReport["status"], string> = {
  open: "Open",
  action_taken: "Action taken",
  no_violation: "No violation",
};

/** Short display form of a UUID: R-1a2b3c. */
export const shortId = (prefix: string, id: string) => `${prefix}-${id.slice(0, 6)}`;

export const TARGET_LABEL: Record<ModReport["target_type"], string> = { video: "Video", user: "Account", comment: "Comment" };

export function policy(r: Pick<ModReport, "reason" | "sub_reason">) {
  return r.sub_reason ? `${r.reason} › ${r.sub_reason}` : r.reason;
}

/** 0:07 from 7000 ms. */
export function clock(ms: number) {
  const s = Math.floor(ms / 1000);
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
}

export function minutes(m: number | null | undefined) {
  if (m == null) return "—";
  if (m < 60) return `${m}m`;
  return m % 60 ? `${Math.floor(m / 60)}h ${m % 60}m` : `${Math.floor(m / 60)}h`;
}

export const when = (iso: string) => new Date(iso).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });

export type Standing = Schemas["AccountStanding"];
export type AccountActionKind = Schemas["AccountActionKind"];

export const STANDING_LABEL: Record<Standing["status"], string> = { restricted: "Restricted", suspended: "Suspended", banned: "Banned" };

export const ACTION_LABEL: Record<AccountActionKind, string> = {
  restrict: "Restricted",
  suspend: "Suspended",
  ban: "Banned",
  reinstate: "Reinstated",
  strike: "Strike",
};

/** Policy reasons for account and content actions (the report reasons). */
export const POLICY_REASONS = [
  "Violence or dangerous acts",
  "Harassment or bullying",
  "Hate speech",
  "Nudity or sexual content",
  "Minor safety",
  "Self-harm or suicide",
  "Misinformation",
  "Spam or scams",
  "Intellectual property",
  "Something else",
] as const;

/** Reasons whose video removals add a strike by default (ADR 0022, OQ-U2). */
export const STRIKE_REASONS: ReadonlySet<string> = new Set(["Minor safety", "Violence or dangerous acts", "Hate speech"]);

export function standingText(s: Standing | undefined) {
  if (!s) return "Good standing";
  return `${STANDING_LABEL[s.status]}${s.until ? ` until ${when(s.until)}` : ""} · ${s.reason}`;
}

export const VIDEO_STATE_LABEL: Record<Schemas["VideoState"], string> = {
  awaiting_upload: "Awaiting upload",
  uploaded: "Uploaded",
  processing: "Processing",
  in_review: "In review (new account)",
  scheduled: "Scheduled",
  published: "Published",
  rejected: "Rejected",
  removed: "Removed",
};
