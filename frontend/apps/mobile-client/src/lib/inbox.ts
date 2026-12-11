import { unwrap, type Schemas } from "@loop/api-client";
import * as Crypto from "expo-crypto";
import { useCallback, useEffect, useRef, useState } from "react";
import { useApi } from "./api";

// Activity and direct messages (ADR 0013). There is no realtime channel
// yet, so open screens poll: lists every 20 seconds, an open conversation
// every 5.
const LIST_POLL_MS = 20_000;
const THREAD_POLL_MS = 5_000;

export type Notification = Schemas["Notification"];
export type Conversation = Schemas["Conversation"];
export type Message = Schemas["Message"];

/** Runs load now and every ms while mounted; returns a manual refresh. */
export function usePoll(load: () => Promise<void>, ms: number, enabled = true): () => Promise<void> {
  const ref = useRef(load);
  ref.current = load;
  useEffect(() => {
    if (!enabled) return;
    void ref.current();
    const t = setInterval(() => void ref.current(), ms);
    return () => clearInterval(t);
  }, [ms, enabled]);
  return useCallback(() => ref.current(), []);
}

/** The caller's activity, newest first; opening it marks everything read. */
export function useNotifications(): { items: Notification[]; loading: boolean } {
  const { api, me } = useApi();
  const [items, setItems] = useState<Notification[]>([]);
  const [loading, setLoading] = useState(true);
  const marked = useRef(false);
  usePoll(
    async () => {
      try {
        const page = unwrap(await api.GET("/notifications", { params: { query: { limit: 50 } } }));
        setItems(page.items);
        if (!marked.current && page.items.some((n) => !n.read)) {
          marked.current = true;
          await api.POST("/notifications/read", {});
        }
      } catch {
        // Keep what is on screen; the next poll retries.
      } finally {
        setLoading(false);
      }
    },
    LIST_POLL_MS,
    !!me,
  );
  return { items, loading };
}

/** Unread activity count for the Inbox badge. */
export function useUnreadCount(): number {
  const { api, me } = useApi();
  const [n, setN] = useState(0);
  usePoll(
    async () => {
      try {
        setN(unwrap(await api.GET("/notifications/unread")).count);
      } catch {
        // Badge stays as it was.
      }
    },
    LIST_POLL_MS,
    !!me,
  );
  return n;
}

/**
 * Conversations with at least one message, most recent first: the inbox, or
 * with requests the message requests (people the caller does not follow
 * who wrote first; OQ-N3, ADR 0013).
 */
export function useConversations(requests = false): { items: Conversation[]; loading: boolean } {
  const { api, me } = useApi();
  const [items, setItems] = useState<Conversation[]>([]);
  const [loading, setLoading] = useState(true);
  usePoll(
    async () => {
      try {
        setItems(unwrap(await api.GET("/conversations", { params: { query: { limit: 50, requests } } })).items);
      } catch {
        // Keep what is on screen.
      } finally {
        setLoading(false);
      }
    },
    LIST_POLL_MS,
    !!me,
  );
  return { items, loading };
}

/** Opens (or finds) the conversation with a user and returns its ID. */
export async function openConversation(api: ReturnType<typeof useApi>["api"], userId: string): Promise<string> {
  return unwrap(await api.POST("/conversations", { body: { user_id: userId } })).id;
}

export type ThreadState = {
  conversation: Conversation | null;
  /** Oldest first, for display. */
  messages: Message[];
  error: "not_found" | "blocked" | null;
  send: (text: string) => Promise<boolean>;
  /** Moves a message request to the inbox. */
  accept: () => Promise<boolean>;
};

/** One conversation: polls for new messages, sends, and marks read. */
export function useThread(id: string | undefined): ThreadState {
  const { api, me } = useApi();
  const [messages, setMessages] = useState<Message[]>([]);
  const [conversation, setConversation] = useState<Conversation | null>(null);
  const [error, setError] = useState<ThreadState["error"]>(null);
  const lastRead = useRef<string | null>(null);
  const valid = !!id && /^[0-9a-f-]{36}$/i.test(id);

  const refresh = usePoll(
    async () => {
      if (!valid) return;
      const res = await api.GET("/conversations/{conversation_id}/messages", { params: { path: { conversation_id: id! }, query: { limit: 100 } } });
      if (res.response.status === 404) return setError("not_found");
      let page;
      try {
        page = unwrap(res);
      } catch {
        return;
      }
      setError(null);
      setMessages([...page.items].reverse());
      const newest = page.items[0];
      if (newest && newest.sender_id !== me?.id && lastRead.current !== newest.id) {
        lastRead.current = newest.id;
        await api.POST("/conversations/{conversation_id}/read", { params: { path: { conversation_id: id! } } }).catch(() => undefined);
      }
    },
    THREAD_POLL_MS,
    valid && !!me,
  );

  useEffect(() => {
    if (!valid || !me) return;
    // The lists carry the other member; find this conversation in the
    // inbox, else in the message requests.
    void (async () => {
      try {
        for (const requests of [false, true]) {
          const page = unwrap(await api.GET("/conversations", { params: { query: { limit: 100, requests } } }));
          const found = page.items.find((c) => c.id === id);
          if (found) return setConversation(found);
        }
      } catch {
        // The header falls back to a generic title.
      }
    })();
  }, [api, id, me, valid]);

  const send = useCallback(
    async (text: string) => {
      const body = text.trim();
      if (!valid || !body) return false;
      const res = await api.POST("/conversations/{conversation_id}/messages", {
        params: { path: { conversation_id: id! }, header: { "Idempotency-Key": Crypto.randomUUID() } },
        body: { body },
      });
      if (res.response.status === 403) {
        setError("blocked");
        return false;
      }
      try {
        const m = unwrap(res);
        setMessages((cur) => [...cur, m]);
        // Replying accepts a request.
        setConversation((c) => (c ? { ...c, request: false } : c));
        void refresh();
        return true;
      } catch {
        return false;
      }
    },
    [api, id, refresh, valid],
  );

  const accept = useCallback(async () => {
    if (!valid) return false;
    const res = await api.PUT("/conversations/{conversation_id}/acceptance", { params: { path: { conversation_id: id! } } });
    if (res.response.status === 403) {
      setError("blocked");
      return false;
    }
    if (!res.response.ok) return false;
    setConversation((c) => (c ? { ...c, request: false } : c));
    return true;
  }, [api, id, valid]);

  return { conversation, messages, error, send, accept };
}
