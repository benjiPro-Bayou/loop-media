import type { Schemas } from "@loop/api-client";
import { color } from "./theme";

// Customer support tickets (POST/GET /support/tickets). Labels shared by
// the support screens.
export type Ticket = Schemas["SupportTicket"];
export type TicketDetail = Schemas["SupportTicketDetail"];
export type Category = Schemas["TicketCategory"];

export const CATEGORIES: { id: Category; label: string }[] = [
  { id: "account", label: "Account & sign-in" },
  { id: "payments", label: "Coins & payouts" },
  { id: "content", label: "My videos" },
  { id: "safety", label: "Safety" },
  { id: "other", label: "Something else" },
];

export const STATUS: Record<Schemas["TicketStatus"], { label: string; bg: string; fg: string }> = {
  new: { label: "Sent", bg: color.line, fg: color.text },
  open: { label: "In progress", bg: color.line, fg: color.text },
  pending: { label: "Replied", bg: color.accent, fg: color.onAccent },
  solved: { label: "Solved", bg: color.line, fg: color.muted },
};

export const shortDate = (iso: string) => new Date(iso).toLocaleDateString([], { month: "short", day: "numeric" });
