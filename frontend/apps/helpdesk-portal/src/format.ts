import type { Schemas } from "@loop/api-client";

export type Ticket = Schemas["HelpdeskTicket"];
export type TicketDetail = Schemas["HelpdeskTicketDetail"];
export type View = "mine" | "unassigned" | "pending" | "solved";

export const VIEWS: { id: View; label: string }[] = [
  { id: "mine", label: "My queue" },
  { id: "unassigned", label: "Unassigned" },
  { id: "pending", label: "Waiting" },
  { id: "solved", label: "Solved" },
];

export const STATUS_LABEL: Record<Schemas["TicketStatus"], string> = { new: "New", open: "Open", pending: "Waiting on customer", solved: "Solved" };

export const CATEGORY_LABEL: Record<Schemas["TicketCategory"], string> = {
  account: "Account",
  payments: "Payments",
  content: "Content",
  safety: "Safety",
  other: "Other",
};

export const PRIORITIES: Schemas["TicketPriority"][] = ["low", "normal", "high", "urgent"];

/** SUP-10001. */
export const ticketRef = (n: number) => `SUP-${n}`;

function span(min: number) {
  if (min < 60) return `${min}m`;
  const h = Math.floor(min / 60);
  if (h < 24) return min % 60 ? `${h}h ${min % 60}m` : `${h}h`;
  return `${Math.floor(h / 24)}d`;
}

/**
 * First-response clock for a queue row: "due in 3h", "overdue 25m", or
 * empty once answered or solved.
 */
export function slaLabel(t: Pick<Ticket, "sla_due_at" | "first_response_at" | "status">, now = Date.now()): { text: string; late: boolean } {
  if (t.status === "solved" || t.status === "pending") return { text: "", late: false };
  const min = Math.round((new Date(t.sla_due_at).getTime() - now) / 60000);
  if (t.first_response_at && t.status !== "open") return { text: "", late: false };
  return min >= 0 ? { text: `due in ${span(min)}`, late: false } : { text: `overdue ${span(-min)}`, late: true };
}

export const time = (iso: string) => new Date(iso).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
export const day = (iso: string) => new Date(iso).toLocaleDateString(undefined, { dateStyle: "medium" });

/** An amount in a currency's minor units, e.g. 999 USD → "$9.99". */
export function money(minor: number, currency: string): string {
  let digits = 2;
  try {
    digits = new Intl.NumberFormat("en", { style: "currency", currency }).resolvedOptions().maximumFractionDigits ?? 2;
  } catch {
    // unknown currency code: two digits
  }
  try {
    return new Intl.NumberFormat(undefined, { style: "currency", currency }).format(minor / 10 ** digits);
  } catch {
    return `${(minor / 10 ** digits).toFixed(digits)} ${currency}`;
  }
}
