import { unwrap, type Schemas, type Video } from "@loop/api-client";
import * as Crypto from "expo-crypto";
import { useCallback, useEffect, useState, useSyncExternalStore } from "react";
import { useApi } from "./api";

// Discover, sounds, LIVE search and playlists (ADR 0041).
export type Sound = Schemas["Sound"];
export type Playlist = Schemas["Playlist"];
export type Trends = Schemas["Trends"];

export interface Loaded<T> {
  data: T;
  loading: boolean;
  failed: boolean;
  reload: () => void;
}

/** Runs fetcher when its inputs change; keeps the last good answer. */
export function useLoad<T>(fetcher: (() => Promise<T>) | null, empty: T, deps: unknown[]): Loaded<T> {
  const [state, setState] = useState<{ data: T; loading: boolean; failed: boolean }>({ data: empty, loading: !!fetcher, failed: false });
  const [tick, setTick] = useState(0);
  useEffect(() => {
    if (!fetcher) return setState({ data: empty, loading: false, failed: false });
    let live = true;
    setState((s) => ({ ...s, loading: true, failed: false }));
    fetcher()
      .then((data) => live && setState({ data, loading: false, failed: false }))
      .catch(() => live && setState((s) => ({ ...s, loading: false, failed: true })));
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [...deps, tick, !!fetcher]);
  const reload = useCallback(() => setTick((t) => t + 1), []);
  return { ...state, reload };
}

export function useTrends(): Loaded<Trends> {
  const { api } = useApi();
  return useLoad(() => api.GET("/discover/trends").then(unwrap), { hashtags: [], sounds: [] }, [api]);
}

/** The first videos of a hashtag, for Discover's rows. */
export function useHashtagVideos(tag: string, limit = 4): Loaded<Video[]> {
  const { api } = useApi();
  return useLoad(() => api.GET("/search/videos", { params: { query: { q: `#${tag}`, limit } } }).then((r) => unwrap(r).items), [], [api, tag, limit]);
}

// Every feed slide names its sound: each sound is fetched once per run.
const sounds = new Map<string, Promise<Sound>>();

export function useSound(id: string | undefined): Loaded<Sound | null> {
  const { api } = useApi();
  const fetchSound = (sid: string) => {
    let p = sounds.get(sid);
    if (!p) {
      p = api.GET("/sounds/{sound_id}", { params: { path: { sound_id: sid } } }).then(unwrap);
      p.catch(() => sounds.delete(sid));
      sounds.set(sid, p);
    }
    return p;
  };
  return useLoad(id ? () => fetchSound(id) : null, null, [api, id]);
}

export function useSoundVideos(id: string | undefined, limit = 30): Loaded<Video[]> {
  const { api } = useApi();
  return useLoad(
    id ? () => api.GET("/sounds/{sound_id}/videos", { params: { path: { sound_id: id }, query: { limit } } }).then((r) => unwrap(r).items) : null,
    [],
    [api, id, limit],
  );
}

export function useSoundSearch(q: string): Loaded<Sound[]> {
  const { api } = useApi();
  return useLoad(q.trim() ? () => api.GET("/search/sounds", { params: { query: { q: q.trim(), limit: 30 } } }).then((r) => unwrap(r).items) : null, [], [api, q]);
}

export function useLiveSearch(q: string): Loaded<Schemas["LiveStream"][]> {
  const { api } = useApi();
  return useLoad(q.trim() ? () => api.GET("/search/live", { params: { query: { q: q.trim(), limit: 30 } } }).then((r) => unwrap(r).items) : null, [], [api, q]);
}

export function usePlaylists(userId: string | undefined): Loaded<Playlist[]> {
  const { api } = useApi();
  return useLoad(
    userId ? () => api.GET("/users/{user_id}/playlists", { params: { path: { user_id: userId }, query: { limit: 50 } } }).then((r) => unwrap(r).items) : null,
    [],
    [api, userId],
  );
}

export function usePlaylistVideos(id: string | undefined): Loaded<Video[]> {
  const { api } = useApi();
  return useLoad(
    id ? () => api.GET("/playlists/{playlist_id}/videos", { params: { path: { playlist_id: id }, query: { limit: 100 } } }).then((r) => unwrap(r).items) : null,
    [],
    [api, id],
  );
}

type Api = ReturnType<typeof useApi>["api"];

export const playlists = {
  create: (api: Api, name: string) =>
    api.POST("/playlists", { params: { header: { "Idempotency-Key": Crypto.randomUUID() } }, body: { name } }).then(unwrap),
  rename: (api: Api, id: string, name: string) => api.PATCH("/playlists/{playlist_id}", { params: { path: { playlist_id: id } }, body: { name } }).then(unwrap),
  remove: (api: Api, id: string) => api.DELETE("/playlists/{playlist_id}", { params: { path: { playlist_id: id } } }).then(unwrap),
  add: (api: Api, id: string, video: string) =>
    api.PUT("/playlists/{playlist_id}/videos/{video_id}", { params: { path: { playlist_id: id, video_id: video } } }).then(unwrap),
  take: (api: Api, id: string, video: string) =>
    api.DELETE("/playlists/{playlist_id}/videos/{video_id}", { params: { path: { playlist_id: id, video_id: video } } }).then(unwrap),
};

// The list the Watch screen plays: a sound's, a hashtag's or a
// playlist's videos, opened at one of them.
let watch: { videos: Video[]; start: number } = { videos: [], start: 0 };
const watchSubs = new Set<() => void>();
export function setWatchList(videos: Video[], start: number) {
  watch = { videos, start };
  watchSubs.forEach((f) => f());
}
export function useWatchList() {
  return useSyncExternalStore(
    (f) => {
      watchSubs.add(f);
      return () => watchSubs.delete(f);
    },
    () => watch,
  );
}

/** "1:05" from milliseconds. */
export function clock(ms: number): string {
  const s = Math.round(ms / 1000);
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
}
