import type { Schemas } from "@loop/api-client";
import * as Crypto from "expo-crypto";
import { useCallback, useState } from "react";
import { useApi } from "./api";
import { usePoll } from "./inbox";

// LIVE battles (ADR 0058). Two LIVE hosts face off for 1, 3 or 5 minutes;
// the coins of gifts sent to each side are its score. Screens poll the
// battle every 2 seconds while it matters.
const BATTLE_POLL_MS = 2_000;

export type Battle = Schemas["LiveBattle"];
export type BattleSide = Schemas["LiveBattleSide"];
export const BATTLE_LENGTHS = [60, 180, 300] as const;

/** The battle on a stream (an invite, running, or just ended), or null. */
export function useBattle(streamId: string | undefined, enabled: boolean): { battle: Battle | null; refresh: () => Promise<void> } {
  const { api, me } = useApi();
  const [battle, setBattle] = useState<Battle | null>(null);
  const refresh = usePoll(
    async () => {
      if (!streamId) return;
      const r = await api.GET("/live/streams/{stream_id}/battle", { params: { path: { stream_id: streamId } } });
      if (r.data) setBattle(r.data);
      else if (r.response.status === 404) setBattle(null);
    },
    BATTLE_POLL_MS,
    enabled && !!streamId && !!me,
  );
  return { battle, refresh };
}

/** Invite and answer; each returns an error message or null. */
export function useBattleActions(): {
  invite: (from: string, to: string, durationS: (typeof BATTLE_LENGTHS)[number]) => Promise<string | null>;
  answer: (id: string, answer: "accept" | "decline" | "cancel") => Promise<string | null>;
} {
  const { api } = useApi();
  const invite = useCallback(
    async (from: string, to: string, durationS: (typeof BATTLE_LENGTHS)[number]) => {
      const r = await api.POST("/live/streams/{stream_id}/battles", {
        params: { path: { stream_id: from }, header: { "Idempotency-Key": Crypto.randomUUID() } },
        body: { opponent_stream_id: to, duration_s: durationS },
      });
      return r.error ? (r.error.detail ?? r.error.title) : null;
    },
    [api],
  );
  const answer = useCallback(
    async (id: string, ans: "accept" | "decline" | "cancel") => {
      const r = await api.POST("/live/battles/{battle_id}/answer", { params: { path: { battle_id: id } }, body: { answer: ans } });
      return r.error ? (r.error.detail ?? r.error.title) : null;
    },
    [api],
  );
  return { invite, answer };
}

/** This stream's side and the other one. */
export function sides(b: Battle, streamId: string): { mine: BattleSide; theirs: BattleSide; won: boolean | null } {
  const inviter = b.inviter.stream_id === streamId;
  const mine = inviter ? b.inviter : b.invitee;
  const theirs = inviter ? b.invitee : b.inviter;
  const won = !b.winner || b.winner === "draw" ? null : (b.winner === "inviter") === inviter;
  return { mine, theirs, won };
}

/** Seconds left in a running battle. */
export function secondsLeft(b: Battle, now = Date.now()): number {
  return b.ends_at ? Math.max(0, Math.ceil((new Date(b.ends_at).getTime() - now) / 1000)) : 0;
}

export function clock(s: number): string {
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
}
