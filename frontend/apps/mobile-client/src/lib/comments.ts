import { unwrap, type Comment } from "@loop/api-client";
import * as Crypto from "expo-crypto";
import { useCallback, useMemo, useState } from "react";
import { useApi } from "./api";
import type { Gift } from "./coins";
import { adjustComments } from "./videos";

// Comments on one video (ADR 0059): top comments, their replies, and what
// the caller may do with each. Every change is made on the server first,
// then in the list, so the list never shows something that was refused.
export type CommentSort = "top" | "oldest";
export const MAX_COMMENT = 500;
const PAGE = 20;

interface Replies {
  items: Comment[];
  /** undefined: not loaded; null: all loaded. */
  cursor: string | null | undefined;
}

export function useComments(videoId: string | undefined) {
  const { api } = useApi();
  const [items, setItems] = useState<Comment[]>([]);
  const [cursor, setCursor] = useState<string | null | undefined>(undefined);
  const [replies, setReplies] = useState<Record<string, Replies>>({});
  const [loading, setLoading] = useState(false);

  /** Changes one comment wherever it is shown. */
  const patch = useCallback((id: string, change: (c: Comment) => Comment) => {
    const each = (list: Comment[]) => list.map((c) => (c.id === id ? change(c) : c));
    setItems(each);
    setReplies((all) => Object.fromEntries(Object.entries(all).map(([k, r]) => [k, { ...r, items: each(r.items) }])));
  }, []);

  const load = useCallback(
    async (sort: CommentSort, from?: string) => {
      if (!videoId) return;
      setLoading(true);
      if (!from) {
        setItems([]);
        setReplies({});
        setCursor(undefined);
      }
      try {
        const page = unwrap(
          await api.GET("/videos/{video_id}/comments", { params: { path: { video_id: videoId }, query: { sort, limit: PAGE, ...(from ? { cursor: from } : {}) } } }),
        );
        setItems((prev) => (from ? [...prev, ...page.items.filter((c) => !prev.some((p) => p.id === c.id))] : page.items));
        setCursor(page.next_cursor);
      } finally {
        setLoading(false);
      }
    },
    [api, videoId],
  );

  const loadReplies = useCallback(
    async (parent: string, from?: string | null) => {
      const page = unwrap(await api.GET("/comments/{comment_id}/replies", { params: { path: { comment_id: parent }, query: { limit: PAGE, ...(from ? { cursor: from } : {}) } } }));
      setReplies((all) => {
        const have = from ? (all[parent]?.items ?? []) : [];
        return { ...all, [parent]: { items: [...have, ...page.items.filter((c) => !have.some((h) => h.id === c.id))], cursor: page.next_cursor } };
      });
    },
    [api],
  );
  const hideReplies = useCallback((parent: string) => setReplies(({ [parent]: _, ...rest }) => rest), []);

  const add = useCallback(
    async (body: string, parent?: Comment) => {
      if (!videoId) return;
      const c = unwrap(
        await api.POST("/videos/{video_id}/comments", {
          params: { path: { video_id: videoId }, header: { "Idempotency-Key": Crypto.randomUUID() } },
          body: { body, ...(parent ? { parent_id: parent.id } : {}) },
        }),
      );
      adjustComments(videoId, 1);
      if (!parent) return setItems((prev) => [c, ...prev]);
      patch(parent.id, (p) => ({ ...p, replies_count: p.replies_count + 1 }));
      await loadReplies(parent.id);
    },
    [api, videoId, patch, loadReplies],
  );

  const edit = useCallback(
    async (c: Comment, body: string) => {
      const next = unwrap(await api.PATCH("/comments/{comment_id}", { params: { path: { comment_id: c.id } }, body: { body } }));
      patch(c.id, () => next);
    },
    [api, patch],
  );

  /** Takes a comment (and its replies) off the list, without the server. */
  const drop = useCallback(
    (c: Comment) => {
      if (c.parent_id) {
        const parent = c.parent_id;
        setReplies((all) => (all[parent] ? { ...all, [parent]: { ...all[parent], items: all[parent].items.filter((x) => x.id !== c.id) } } : all));
        patch(parent, (p) => ({ ...p, replies_count: Math.max(0, p.replies_count - 1) }));
      } else {
        setItems((prev) => prev.filter((x) => x.id !== c.id));
        hideReplies(c.id);
      }
    },
    [patch, hideReplies],
  );

  const remove = useCallback(
    async (c: Comment) => {
      unwrap(await api.DELETE("/comments/{comment_id}", { params: { path: { comment_id: c.id } } }));
      drop(c);
      if (videoId) adjustComments(videoId, -1 - (c.parent_id ? 0 : c.replies_count));
    },
    [api, drop, videoId],
  );

  const like = useCallback(
    async (c: Comment) => {
      const on = !c.liked;
      const set = (liked: boolean) => patch(c.id, (x) => (x.liked === liked ? x : { ...x, liked, likes_count: x.likes_count + (liked ? 1 : -1) }));
      set(on);
      const path = { params: { path: { comment_id: c.id } } };
      try {
        unwrap(on ? await api.PUT("/comments/{comment_id}/like", path) : await api.DELETE("/comments/{comment_id}/like", path));
      } catch (e) {
        set(!on);
        throw e;
      }
    },
    [api, patch],
  );

  const pin = useCallback(
    async (c: Comment, on: boolean) => {
      const path = { params: { path: { comment_id: c.id } } };
      unwrap(on ? await api.PUT("/comments/{comment_id}/pin", path) : await api.DELETE("/comments/{comment_id}/pin", path));
      setItems((prev) => {
        const next = prev.map((x) => ({ ...x, pinned: on && x.id === c.id }));
        return on ? [...next.filter((x) => x.pinned), ...next.filter((x) => !x.pinned)] : next;
      });
    },
    [api],
  );

  /** Sends one gift for the comment; resolves to the new coin balance. */
  const gift = useCallback(
    async (c: Comment, g: Gift) => {
      const sent = unwrap(
        await api.POST("/comments/{comment_id}/gifts", {
          params: { path: { comment_id: c.id }, header: { "Idempotency-Key": Crypto.randomUUID() } },
          body: { gift_id: g.id, count: 1 },
        }),
      );
      // The badge's totals come from the server; the gift is sent either way.
      const fresh = await api.GET("/comments/{comment_id}", { params: { path: { comment_id: c.id } } }).catch(() => null);
      if (fresh?.data) {
        const next = fresh.data;
        patch(c.id, () => next);
      }
      return sent.balance;
    },
    [api, patch],
  );

  return useMemo(
    () => ({ items, cursor, replies, loading, load, loadReplies, hideReplies, add, edit, drop, remove, like, pin, gift }),
    [items, cursor, replies, loading, load, loadReplies, hideReplies, add, edit, drop, remove, like, pin, gift],
  );
}

/**
 * The comment to suggest a gift for: the best liked one by someone else
 * that has no gift yet. Needs at least one like, so an unread list does
 * not suggest a random person.
 */
export function bestComment(items: Comment[], creatorId: string): Comment | undefined {
  return items
    .filter((c) => c.author_id !== creatorId && !c.gifts && c.likes_count > 0)
    .sort((a, b) => b.likes_count - a.likes_count || b.replies_count - a.replies_count)[0];
}
