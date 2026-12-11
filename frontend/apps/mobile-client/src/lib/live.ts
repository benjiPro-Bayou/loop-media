import { unwrap, type Schemas } from "@loop/api-client";
import * as Crypto from "expo-crypto";
import { useCallback, useState } from "react";
import { useApi } from "./api";
import { usePoll } from "./inbox";

// LIVE (ADR 0020). Creators publish from an RTMPS encoder (OBS or similar)
// with a one-time stream key; viewers play LL-HLS. There is no realtime
// channel yet, so open screens poll: the stream and the viewer heartbeat
// every 15 seconds, chat every 3.
const STREAM_POLL_MS = 15_000;
const CHAT_POLL_MS = 3_000;

export type LiveStream = Schemas["LiveStream"];
export type LiveSetup = Schemas["LiveStreamSetup"];
export type LiveChat = Schemas["LiveChatMessage"];

/** Streams LIVE now, most recent first. */
export function useLiveStreams(enabled = true): { items: LiveStream[]; loading: boolean } {
  const { api, me } = useApi();
  const [items, setItems] = useState<LiveStream[]>([]);
  const [loading, setLoading] = useState(true);
  usePoll(
    async () => {
      try {
        setItems(unwrap(await api.GET("/live/streams", { params: { query: { limit: 50 } } })).items);
      } catch {
        // Keep what is on screen; the next poll retries.
      } finally {
        setLoading(false);
      }
    },
    STREAM_POLL_MS,
    enabled && !!me,
  );
  return { items, loading };
}

/** The signed-in creator's own streams, newest first, including ended ones. */
export function useLiveStreamsMine(): { items: LiveStream[]; loading: boolean } {
  const { api, me } = useApi();
  const [items, setItems] = useState<LiveStream[]>([]);
  const [loading, setLoading] = useState(true);
  usePoll(
    async () => {
      try {
        setItems(unwrap(await api.GET("/live/streams/mine")).items);
      } catch {
        // Keep what is on screen; the next poll retries.
      } finally {
        setLoading(false);
      }
    },
    STREAM_POLL_MS * 6,
    !!me,
  );
  return { items, loading };
}

/**
 * One stream. While `watching`, each poll is a viewer heartbeat (counted
 * for 30 s); otherwise it is a plain read (the creator's own setup screen).
 */
export function useLiveStream(
  id: string | undefined,
  watching: boolean,
  ms = STREAM_POLL_MS,
): { stream: LiveStream | null; missing: boolean; followersOnly: boolean; refresh: () => Promise<void> } {
  const { api, me } = useApi();
  const [stream, setStream] = useState<LiveStream | null>(null);
  const [missing, setMissing] = useState(false);
  // A followers-only stream refuses everyone else with 403.
  const [followersOnly, setFollowersOnly] = useState(false);
  const refresh = usePoll(
    async () => {
      if (!id) return;
      const r = watching
        ? await api.POST("/live/streams/{stream_id}/watch", { params: { path: { stream_id: id } } })
        : await api.GET("/live/streams/{stream_id}", { params: { path: { stream_id: id } } });
      if (r.data) {
        setStream(r.data);
        setMissing(false);
        setFollowersOnly(false);
      } else if (r.response.status === 404) setMissing(true);
      else if (r.response.status === 403) setFollowersOnly(true);
    },
    ms,
    !!id && !!me,
  );
  return { stream, missing, followersOnly, refresh };
}

/** The stream's chat: the latest messages, then new ones as they arrive. */
export function useLiveChat(id: string | undefined, enabled: boolean): { items: LiveChat[]; send: (body: string) => Promise<string | null> } {
  const { api, me } = useApi();
  const [items, setItems] = useState<LiveChat[]>([]);
  const [cursor, setCursor] = useState<string | null>(null);
  const poll = usePoll(
    async () => {
      if (!id) return;
      try {
        const page = unwrap(
          await api.GET("/live/streams/{stream_id}/chat", { params: { path: { stream_id: id }, query: { limit: 50, ...(cursor ? { cursor } : {}) } } }),
        );
        if (page.items.length) setItems((xs) => [...xs, ...page.items.filter((m) => !xs.some((x) => x.id === m.id))].slice(-100));
        if (page.next_cursor) setCursor(page.next_cursor);
      } catch {
        // The next poll retries.
      }
    },
    CHAT_POLL_MS,
    enabled && !!id && !!me,
  );
  const send = useCallback(
    async (body: string): Promise<string | null> => {
      if (!id) return "Not connected";
      const r = await api.POST("/live/streams/{stream_id}/chat", {
        params: { path: { stream_id: id }, header: { "Idempotency-Key": Crypto.randomUUID() } },
        body: { body },
      });
      if (r.error) return r.error.detail ?? r.error.title;
      await poll();
      return null;
    },
    [api, id, poll],
  );
  return { items, send };
}

/** Starts a stream: returns the encoder settings, or a message to show. */
export type LiveEligibility = Schemas["LiveEligibility"];

/** Why the caller can't go LIVE yet, in words (OQ-L4 default). */
export const ELIGIBILITY_TEXT: Record<LiveEligibility["reasons"][number], string> = {
  age_unknown: "Add your date of birth in Settings › Account (you must be 18 or older).",
  under_age: "You must be 18 or older to go LIVE.",
  account_too_new: "Your account must be at least 30 days old.",
  active_strike: "You can go LIVE again once you have no strike from the last 90 days.",
};

/** Whether the caller may go LIVE; null while loading or offline. */
export function useLiveEligibility(): LiveEligibility | null {
  const { api, me } = useApi();
  const [e, setE] = useState<LiveEligibility | null>(null);
  usePoll(
    async () => {
      try {
        setE(unwrap(await api.GET("/live/eligibility")));
      } catch {
        // Leave it unknown; creating the stream checks again.
      }
    },
    STREAM_POLL_MS * 4,
    !!me,
  );
  return e;
}

export async function createLive(
  api: ReturnType<typeof useApi>["api"],
  title: string,
  topic: string,
  followersOnly = false,
): Promise<LiveSetup | string> {
  const r = await api.POST("/live/streams", {
    params: { header: { "Idempotency-Key": Crypto.randomUUID() } },
    body: { title, ...(topic ? { topic } : {}), followers_only: followersOnly },
  });
  return r.data ?? r.error?.detail ?? r.error?.title ?? "Could not start LIVE";
}

export async function endLive(api: ReturnType<typeof useApi>["api"], id: string): Promise<LiveStream | null> {
  const r = await api.POST("/live/streams/{stream_id}/end", { params: { path: { stream_id: id } } });
  return r.data ?? null;
}
