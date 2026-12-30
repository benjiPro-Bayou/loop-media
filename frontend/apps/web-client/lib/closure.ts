import type { Schemas } from "@loop/api-client";

// Words for closing an account (ADR 0066).

/** What a closed account's owner reads when they open the app. */
export function closedText(c: Schemas["AccountClosure"]): { title: string; detail: string; back: string } {
  if (c.kind === "deletion") {
    const day = c.erase_at ? new Date(c.erase_at).toLocaleDateString(undefined, { day: "numeric", month: "long", year: "numeric" }) : "soon";
    return {
      title: "Your account is being deleted",
      detail: `Nobody can see it now. On ${day} everything is erased for good. Until then you can keep it.`,
      back: "Keep my account",
    };
  }
  return { title: "Your account is deactivated", detail: "Nobody can see it. Everything is still here for when you want to come back.", back: "Bring my account back" };
}

/** What closing does, for the page that asks first. */
export const CLOSING = {
  deactivated: {
    title: "Deactivate account",
    points: [
      "Your profile, videos and comments are hidden from everyone.",
      "Nothing is deleted.",
      "Sign in whenever you want to bring it back.",
    ],
    button: "Deactivate",
  },
  deletion: {
    title: "Delete account",
    points: [
      "Your profile, videos and comments are hidden right away.",
      "You have 30 days to change your mind: just sign in.",
      "After that, your profile, videos, comments, likes and messages are erased for good.",
      "Unused coins and earnings not paid out yet are lost.",
      "Payment and order records are kept, as the law asks, without your name and address.",
    ],
    button: "Delete my account",
  },
} as const;
export type Closing = keyof typeof CLOSING;
