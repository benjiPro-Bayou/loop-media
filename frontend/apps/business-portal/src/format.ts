import type { Schemas } from "@loop/api-client";

export type Advertiser = Schemas["Advertiser"];
export type Campaign = Schemas["Campaign"];
export type Stats = Schemas["AdsStats"];
export type Category = Schemas["AdvertiserCategory"];
export type Reason = Schemas["RejectReason"];

export const CATEGORY_LABEL: Record<Category, string> = {
  alcohol: "Alcohol",
  beauty: "Beauty",
  electronics: "Electronics",
  entertainment: "Entertainment",
  financial: "Financial services",
  food: "Food & drink",
  gaming: "Gaming",
  health: "Health",
  retail: "Retail",
  travel: "Travel",
  other: "Other",
  gambling: "Gambling",
  crypto: "Crypto",
  weapons: "Weapons",
  adult: "Adult",
  tobacco_vaping: "Tobacco & vaping",
};

/** Categories Loop does not advertise (core-api's ads.BannedCategories, ADR 0019). */
export const BANNED: Category[] = ["gambling", "crypto", "weapons", "adult", "tobacco_vaping"];

/** Categories that need a closer look (core-api's ads.RestrictedCategories). */
export const RESTRICTED: Category[] = ["alcohol", "financial", "health"];

/** Categories that must give a licence number (core-api's ads.LicenceCategories). */
export const LICENCE: Category[] = ["financial"];

export const REASON_LABEL: Record<Reason, string> = {
  misleading_claims: "Misleading claims",
  restricted_category: "Restricted category",
  targets_minors: "Appeals to minors",
  landing_page: "Landing page problem",
  brand_safety: "Brand safety",
  creative_quality: "Creative quality",
  other: "Other",
};

export const STATUS_LABEL: Record<Campaign["status"], string> = { in_review: "In review", approved: "Approved", rejected: "Rejected", paused: "Paused" };
export const STATUS_TONE: Record<Campaign["status"], "ok" | "warn" | "bad" | undefined> = { in_review: "warn", approved: "ok", rejected: "bad", paused: undefined };
export const KYB_LABEL: Record<Advertiser["kyb_status"], string> = { pending: "KYB pending", verified: "Verified", rejected: "KYB rejected" };
export const KYB_TONE: Record<Advertiser["kyb_status"], "ok" | "warn" | "bad"> = { pending: "warn", verified: "ok", rejected: "bad" };
export const FORMAT_LABEL: Record<Campaign["format"], string> = { spark: "Spark ad", in_feed: "In-feed" };

/** "us, ca  US" → ["CA", "US"]; null when any entry is not a two-letter code or the list is empty or over 50. */
export function parseCountries(input: string): string[] | null {
  const parts = input
    .split(/[\s,;]+/)
    .map((p) => p.trim().toUpperCase())
    .filter(Boolean);
  if (!parts.length || parts.some((p) => !/^[A-Z]{2}$/.test(p))) return null;
  const out = [...new Set(parts)].sort();
  return out.length > 50 ? null : out;
}

/** Brand-safety hashtags: "#news, crash" -> ["crash", "news"]. The API checks the limit (20). */
export function parseTags(input: string): string[] {
  const tags = input
    .split(/[\s,;]+/)
    .map((p) => p.replace(/^#+/, "").trim().toLowerCase())
    .filter(Boolean);
  return [...new Set(tags)].sort();
}

/** Countries for a card: the first few, then "+N". */
export function countriesLabel(c: string[], max = 3): string {
  return c.length <= max ? c.join(", ") : `${c.slice(0, max).join(", ")} +${c.length - max}`;
}

/** "2026-12-15" → "Dec 15, 2026", without shifting the day across time zones. */
export function day(iso: string): string {
  const [y, m, d] = iso.split("-").map(Number);
  return new Date(Date.UTC(y!, m! - 1, d!)).toLocaleDateString("en", { month: "short", day: "numeric", year: "numeric", timeZone: "UTC" });
}
