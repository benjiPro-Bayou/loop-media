import { unwrap, type Schemas, type Video } from "@loop/api-client";
import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from "react";
import { useApi } from "./api";
import { seed, seedFollow, useEngagement } from "./engagement";

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

type Api = ReturnType<typeof useApi>["api"];

// Videos the caller changed (or deleted: null) since a list was loaded, so
// every grid and player shows it at once (ADR 0062).
const edits = new Map<string, Video | null>();
const editSubs = new Set<() => void>();
let editVersion = 0;
function recordEdit(id: string, v: Video | null) {
  edits.set(id, v);
  editVersion++;
  editSubs.forEach((fn) => fn());
}

/** The list with the caller's own changes applied and deleted videos left out. */
export function useEdited(videos: Video[]): Video[] {
  useSyncExternalStore(
    (fn) => {
      editSubs.add(fn);
      return () => editSubs.delete(fn);
    },
    () => editVersion,
  );
  return videos.flatMap((v) => {
    const e = edits.get(v.id);
    // The feed's promotion is not part of a changed video.
    return e === undefined ? [v] : e ? [{ ...e, promotion: v.promotion }] : [];
  });
}

export async function updateVideo(api: Api, id: string, body: Schemas["VideoOptionsPatch"]): Promise<void> {
  recordEdit(id, unwrap(await api.PATCH("/videos/{video_id}", { params: { path: { video_id: id } }, body })));
}

export async function deleteVideo(api: Api, id: string): Promise<void> {
  unwrap(await api.DELETE("/videos/{video_id}", { params: { path: { video_id: id } } }));
  recordEdit(id, null);
}

export interface Paged<T> {
  items: T[];
  loading: boolean;
  failed: boolean;
  /** Loads the next page, when there is one. */
  more: () => void;
}

/** A cursor-paged list. A page can be short or empty before the end. */
function usePaged<T>(fetchPage: ((cursor?: string) => Promise<{ items: T[]; next_cursor?: string | null }>) | null, key: string): Paged<T> {
  const [state, setState] = useState<{ items: T[]; cursor?: string | null; loading: boolean; failed: boolean }>({ items: [], loading: !!fetchPage, failed: false });
  const run = useRef(0);
  const fetcher = useRef(fetchPage);
  fetcher.current = fetchPage;
  const load = useCallback(async (from?: string) => {
    const mine = from ? run.current : ++run.current;
    if (!fetcher.current) return setState({ items: [], loading: false, failed: false });
    setState((s) => ({ items: from ? s.items : [], loading: true, failed: false }));
    try {
      let page = await fetcher.current(from);
      // Skip pages whose videos are all hidden from the caller.
      for (let i = 0; i < 5 && !page.items.length && page.next_cursor; i++) page = await fetcher.current(page.next_cursor);
      if (mine === run.current) setState((s) => ({ items: [...s.items, ...page.items], cursor: page.next_cursor ?? null, loading: false, failed: false }));
    } catch {
      if (mine === run.current) setState((s) => ({ ...s, cursor: from, loading: false, failed: true }));
    }
  }, []);
  useEffect(() => {
    void load();
  }, [load, key]);
  const more = useCallback(() => {
    if (state.cursor && !state.loading) void load(state.cursor);
  }, [load, state.cursor, state.loading]);
  return { items: state.items, loading: state.loading, failed: state.failed, more };
}

/** Videos the caller saved, or a user liked (ADR 0062) or reposted (ADR 0067). */
export function useVideoList(kind: "saved" | "liked" | "reposts", userId: string | undefined, enabled = true): Paged<Video> {
  const { api } = useApi();
  const on = enabled && !!userId && UUID.test(userId);
  const list = usePaged<Video>(
    on
      ? async (cursor) => {
          const query = { limit: 30, ...(cursor ? { cursor } : {}) };
          return unwrap(
            kind === "saved"
              ? await api.GET("/users/me/saves", { params: { query } })
              : await api.GET(kind === "liked" ? "/users/{user_id}/likes" : "/users/{user_id}/reposts", { params: { path: { user_id: userId! }, query } }),
          );
        }
      : null,
    `${kind}:${userId}:${on}`,
  );
  return { ...list, items: useEdited(list.items) };
}

/** People: a user's followers or following, the accounts the caller blocked, who asked to follow the caller, or accounts like a user (ADR 0067). */
export function usePeople(kind: "followers" | "following" | "blocked" | "requests" | "suggested", userId?: string): Paged<Schemas["User"]> {
  const { api } = useApi();
  return usePaged<Schemas["User"]>(
    kind === "blocked" || kind === "requests" || (userId && UUID.test(userId))
      ? async (cursor) => {
          const query = { limit: 50, ...(cursor ? { cursor } : {}) };
          if (kind === "blocked") return unwrap(await api.GET("/users/me/blocks", { params: { query } }));
          if (kind === "requests") return unwrap(await api.GET("/users/me/follow-requests", { params: { query } }));
          if (kind === "suggested") return unwrap(await api.GET("/users/{user_id}/suggestions", { params: { path: { user_id: userId! } } }));
          const params = { path: { user_id: userId! }, query };
          return unwrap(kind === "followers" ? await api.GET("/users/{user_id}/followers", { params }) : await api.GET("/users/{user_id}/following", { params }));
        }
      : null,
    `${kind}:${userId ?? ""}`,
  );
}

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
  return { videos: useEdited(videos), loading };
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
          seedFollow(p.id, p);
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
        seed("repost", videoId, !!s.reposted);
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
