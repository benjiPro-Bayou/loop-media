import { unwrap, type Schemas, type Video } from "@loop/api-client";
import { useEffect, useState, useSyncExternalStore } from "react";
import { useApi } from "./api";
import { seed, useEngagement } from "./engagement";

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** A creator's videos for profile grids (the creator also sees drafts). */
export function useCreatorVideos(creatorId: string | undefined): { videos: Video[]; loading: boolean } {
  const { api } = useApi();
  const [videos, setVideos] = useState<Video[]>([]);
  const [loading, setLoading] = useState(false);
  useEffect(() => {
    if (!creatorId || !UUID.test(creatorId)) return;
    let live = true;
    setLoading(true);
    void (async () => {
      const out: Video[] = [];
      let cursor: string | undefined;
      try {
        for (let i = 0; i < 5; i++) {
          const page = unwrap(
            await api.GET("/users/{user_id}/videos", { params: { path: { user_id: creatorId }, query: { limit: 50, ...(cursor ? { cursor } : {}) } } }),
          );
          out.push(...page.items);
          if (!page.next_cursor) break;
          cursor = page.next_cursor;
        }
      } catch {
        // An empty grid is the fallback.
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

/**
 * A user's profile with counts. Seeds the follow and block cache, and
 * adjusts the follower count when the caller follows or unfollows here.
 */
// Feed slides share one request per creator; a profile screen (fresh)
// always asks again so its counts are current.
const profiles = new Map<string, Promise<Schemas["UserProfile"]>>();

export function useProfile(userId: string | undefined, opts: { fresh?: boolean } = { fresh: true }): { profile: Schemas["UserProfile"] | null; followers: number } {
  const { api } = useApi();
  const eng = useEngagement();
  const [profile, setProfile] = useState<Schemas["UserProfile"] | null>(null);
  useEffect(() => {
    if (!userId || !UUID.test(userId)) return setProfile(null);
    let live = true;
    let req = opts.fresh ? undefined : profiles.get(userId);
    // Only a new request seeds the cache: an older answer must not undo a
    // follow the caller made since.
    const own = !req;
    if (!req) {
      req = api.GET("/users/{user_id}", { params: { path: { user_id: userId } } }).then(unwrap);
      profiles.set(userId, req);
      req.catch(() => profiles.delete(userId));
    }
    req
      .then((p) => {
        if (!live) return;
        if (own) {
          seed("follow", p.id, p.viewer_follows);
          seed("block", p.id, p.viewer_blocks);
        }
        setProfile(p);
      })
      .catch(() => live && setProfile(null));
    return () => {
      live = false;
    };
  }, [api, userId, opts.fresh]);
  const followers = profile ? profile.followers_count - (profile.viewer_follows ? 1 : 0) + (eng.has("follow", profile.id) ? 1 : 0) : 0;
  return { profile, followers };
}

// Comments the caller added or deleted since a video's counts were read.
const commentChanges = new Map<string, number>();
const commentSubs = new Set<() => void>();
function setCommentChange(videoId: string, n: number) {
  commentChanges.set(videoId, n);
  commentSubs.forEach((fn) => fn());
}
export function adjustComments(videoId: string, by: number) {
  setCommentChange(videoId, (commentChanges.get(videoId) ?? 0) + by);
}

/** Like, comment and save counts for a video, following the caller's own taps. */
export function useVideoStats(videoId: string): { likes: number; comments: number; saves: number } | null {
  const { api } = useApi();
  const eng = useEngagement();
  const [stats, setStats] = useState<Schemas["VideoStats"] | null>(null);
  const commentChange = useSyncExternalStore(
    (fn) => {
      commentSubs.add(fn);
      return () => commentSubs.delete(fn);
    },
    () => commentChanges.get(videoId) ?? 0,
  );
  useEffect(() => {
    if (!UUID.test(videoId)) return;
    let live = true;
    api
      .GET("/videos/{video_id}/stats", { params: { path: { video_id: videoId } } })
      .then((r) => {
        const s = unwrap(r);
        if (!live) return;
        seed("like", videoId, s.liked);
        seed("save", videoId, s.saved);
        setCommentChange(videoId, 0);
        setStats(s);
      })
      .catch(() => undefined);
    return () => {
      live = false;
    };
  }, [api, videoId]);
  if (!stats) return null;
  return {
    likes: stats.likes_count - (stats.liked ? 1 : 0) + (eng.has("like", videoId) ? 1 : 0),
    comments: Math.max(0, stats.comments_count + commentChange),
    saves: stats.saves_count - (stats.saved ? 1 : 0) + (eng.has("save", videoId) ? 1 : 0),
  };
}

/** 1234 -> "1.2K", for counts on buttons and profiles. */
export function compact(n: number): string {
  return new Intl.NumberFormat("en-US", { notation: "compact", maximumFractionDigits: 1 }).format(n);
}
