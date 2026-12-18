import { useCallback } from "react";
import { useServer } from "./server";

// Phone sign-up (ADR 0052): the server texts a 6-digit code, then creates
// the account with the number as its username. These endpoints sit
// outside /v1 because the person has no token yet.

type Problem = { title?: string; detail?: string; errors?: { field: string; message: string }[] };

async function post(url: string, body: unknown): Promise<{ ok: boolean; status: number; problem?: Problem }> {
  try {
    const r = await fetch(url, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
    if (r.ok) return { ok: true, status: r.status };
    const problem = (await r.json().catch(() => ({}))) as Problem;
    return { ok: false, status: r.status, problem };
  } catch {
    return { ok: false, status: 0, problem: { detail: "Could not reach Loop. Check your connection." } };
  }
}

function message(p?: Problem): string {
  if (p?.errors?.length) return p.errors.map((e) => e.message).join(". ");
  return p?.detail ?? p?.title ?? "Something went wrong. Try again.";
}

export type NewPhoneAccount = { phone: string; code: string; password: string; firstName: string; lastName: string };

/** Sends a code; resolves to null when sent, else a message. */
export function useSendCode(): (phone: string) => Promise<string | null> {
  const { server } = useServer();
  return useCallback(
    async (phone: string) => {
      const r = await post(`${server.origin}/signup/phone/start`, { phone });
      return r.ok ? null : message(r.problem);
    },
    [server.origin],
  );
}

/** Creates the account; resolves to null when created, else a message. */
export function useCreatePhoneAccount(): (a: NewPhoneAccount) => Promise<string | null> {
  const { server } = useServer();
  return useCallback(
    async (a: NewPhoneAccount) => {
      const r = await post(`${server.origin}/signup/phone/verify`, {
        phone: a.phone,
        code: a.code,
        password: a.password,
        first_name: a.firstName,
        last_name: a.lastName,
      });
      return r.ok ? null : message(r.problem);
    },
    [server.origin],
  );
}
