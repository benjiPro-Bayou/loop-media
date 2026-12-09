import { unwrap, type Video } from "@loop/api-client";
import { useEffect, useState } from "react";
import { useApi } from "./api";

// Published videos by one creator, for profile grids. Until the profiles
// API (S6) has a per-creator listing, this reads up to five pages of the
// public feed and keeps that creator's videos.
export function useCreatorVideos(creatorId: string | undefined): { videos: Video[]; loading: boolean } {
  const { api } = useApi();
  const [videos, setVideos] = useState<Video[]>([]);
  const [loading, setLoading] = useState(false);
  useEffect(() => {
    if (!creatorId) return;
    let live = true;
    setLoading(true);
    void (async () => {
      const out: Video[] = [];
      let cursor: string | undefined;
      try {
        for (let i = 0; i < 5; i++) {
          const page = unwrap(await api.GET("/feed", { params: { query: { limit: 50, ...(cursor ? { cursor } : {}) } } }));
          out.push(...page.items.filter((v) => v.creator_id === creatorId));
          if (!page.next_cursor) break;
          cursor = page.next_cursor;
        }
      } catch {
        // An empty grid is the fallback; the feed screen reports errors.
      }
      if (live) {
        setVideos(out);
        setLoading(false);
      }
    })();
    return () => {
      live = false;
    };
  }, [api, creatorId]);
  return { videos, loading };
}
