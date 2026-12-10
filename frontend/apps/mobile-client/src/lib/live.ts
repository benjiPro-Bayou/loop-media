import { unwrap, type Schemas } from "@loop/api-client";
import * as Crypto from "expo-crypto";
import { useCallback, useState } from "react";
import { useApi } from "./api";
import { usePoll } from "./inbox";

// LIVE (ADR 0020). Creators publish from an RTMP encoder (OBS or similar)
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
export function useLiveStream(id: string | undefined, watching: boolean, ms = STREAM_POLL_MS): { stream: LiveStream | null; missing: boolean; refresh: () => Promise<void> } {
  const { api, me } = useApi();
  const [stream, setStream] = useState<LiveStream | null>(null);
  const [missing, setMissing] = useState(false);
  const refresh = usePoll(
    async () => {
      if (!id) return;
      const r = watching
        ? await api.POST("/live/streams/{stream_id}/watch", { params: { path: { stream_id: id } } })
        : await api.GET("/live/streams/{stream_id}", { params: { path: { stream_id: id } } });
      if (r.data) {
        setStream(r.data);
        setMissing(false);
      } else if (r.response.status === 404) setMissing(true);
    },
    ms,
    !!id && !!me,
  );
  return { stream, missing, refresh };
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
export async function createLive(api: ReturnType<typeof useApi>["api"], title: string, topic: string): Promise<LiveSetup | string> {
  const r = await api.POST("/live/streams", {
    params: { header: { "Idempotency-Key": Crypto.randomUUID() } },
    body: { title, ...(topic ? { topic } : {}) },
  });
  return r.data ?? r.error?.detail ?? r.error?.title ?? "Could not start LIVE";
}

export async function endLive(api: ReturnType<typeof useApi>["api"], id: string): Promise<LiveStream | null> {
  const r = await api.POST("/live/streams/{stream_id}/end", { params: { path: { stream_id: id } } });
  return r.data ?? null;
}
