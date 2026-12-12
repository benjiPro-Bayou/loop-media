import type { Schemas } from "@loop/api-client";

export type Product = Schemas["Product"];
export type Seller = Schemas["Seller"];
export type ProductStatus = Schemas["ProductStatus"];
export type ProductCategory = Schemas["ProductCategory"];

export const CATEGORY_LABEL: Record<ProductCategory, string> = {
  fashion: "Fashion",
  beauty: "Beauty",
  home: "Home",
  kitchen: "Kitchen",
  electronics: "Electronics",
  sports: "Sports",
  toys: "Toys",
  books: "Books",
  crafts: "Crafts",
  other: "Other",
};

export const STATUS_LABEL: Record<ProductStatus, string> = {
  draft: "Draft",
  in_review: "In review",
  live: "Live",
  rejected: "Rejected",
  removed: "Removed",
  archived: "Archived",
};

export const REASON_LABEL: Record<string, string> = {
  photo: "photo",
  description: "description",
  prohibited_item: "prohibited item",
  counterfeit: "counterfeit",
  misleading_price: "misleading price",
  other: "other",
  seller_suspended: "seller suspended",
};

/** Formats minor units (USD cents, ETB santim). */
export function money(m: { currency: string; minor_units: number }): string {
  const major = (m.minor_units / 100).toLocaleString("en", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  return m.currency === "USD" ? `$${major}` : `${major} ${m.currency}`;
}

/** Parses "2,500.50" into minor units, or null. */
export function parseMoney(s: string): number | null {
  const t = s.replace(/[,\s]/g, "");
  if (!/^\d{1,9}(\.\d{1,2})?$/.test(t)) return null;
  const [whole = "0", frac = ""] = t.split(".");
  return Number(whole) * 100 + Number(frac.padEnd(2, "0"));
}

/** The pill a seller sees: stock problems win over Live. */
export function statusPill(p: Product): { label: string; tone: "ok" | "warn" | "bad" | "muted" } {
  if (p.status === "live" && p.stock === 0) return { label: "Out of stock", tone: "bad" };
  if (p.status === "live" && p.stock <= 5) return { label: "Low stock", tone: "warn" };
  if (p.status === "rejected" || p.status === "removed")
    return { label: `${STATUS_LABEL[p.status]}${p.reject_reason ? ` · ${REASON_LABEL[p.reject_reason] ?? p.reject_reason}` : ""}`, tone: "bad" };
  if (p.status === "live") return { label: "Live", tone: "ok" };
  return { label: STATUS_LABEL[p.status], tone: "muted" };
}
