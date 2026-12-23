"use client";
import { unwrap, type Schemas, type Video } from "@loop/api-client";
import { useCallback, useEffect, useRef, useState } from "react";
import { useApi } from "./api";

export type FeedKind = "forYou" | "following";

export interface Feed {
  items: Video[];
  loading: boolean;
  error: string | null;
  /** Every page is loaded. */
  done: boolean;
  /** Loads the next page, or tries again after a failure. */
  more: () => void;
}

/**
 * One feed: For You (ADR 0056), or everyone you follow, newest first (ADR
 * 0065). It loads while it is on; Following starts over each time it is
 * opened, so it has new videos and people followed since.
 */
export function useFeed(kind: FeedKind, on: boolean): Feed {
  const { api } = useApi();
  const [state, setState] = useState<{ items: Video[]; loading: boolean; error: string | null }>({ items: [], loading: false, error: null });
  const cursor = useRef<string | null | undefined>(undefined);
  const busy = useRef(false);
  const run = useRef(0);

  const more = useCallback(async () => {
    if (busy.current || cursor.current === null) return;
    const mine = run.current;
    busy.current = true;
    setState((s) => ({ ...s, loading: true, error: null }));
    try {
      const got: Video[] = [];
      // A page can be empty before the end (muted keywords, private accounts).
      for (let i = 0; i < 5 && !got.length && cursor.current !== null; i++) {
        const params: { query: { limit: number; cursor?: string } } = { query: { limit: 10, ...(cursor.current ? { cursor: cursor.current } : {}) } };
        const page: Schemas["VideoPage"] = unwrap(kind === "forYou" ? await api.GET("/feed", { params }) : await api.GET("/feed/following", { params }));
        if (mine !== run.current) return;
        cursor.current = page.next_cursor ?? null;
        got.push(...page.items);
      }
      setState((s) => {
        // A ranked scroll can repeat a sponsored video; show each once.
        const have = new Set(s.items.map((v) => v.id));
        return { items: [...s.items, ...got.filter((v) => !have.has(v.id))], loading: false, error: null };
      });
    } catch (e) {
      // No retry on its own: that would ask again without a pause.
      if (mine === run.current) setState((s) => ({ ...s, loading: false, error: (e as Error).message }));
    } finally {
      if (mine === run.current) busy.current = false;
    }
  }, [api, kind]);

  useEffect(() => {
    if (!on || (kind === "forYou" && cursor.current !== undefined)) return;
    run.current++;
    busy.current = false;
    cursor.current = undefined;
    setState({ items: [], loading: false, error: null });
    void more();
  }, [on, kind, more]);
  return { ...state, done: cursor.current === null, more: useCallback(() => void more(), [more]) };
}
