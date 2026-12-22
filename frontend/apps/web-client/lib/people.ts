"use client";
import { unwrap, type LoopClient, type Schemas } from "@loop/api-client";
import { useEffect, useState } from "react";
import { useApi } from "./api";

// Profiles by ID, fetched once per page load and shared by every row that
// names the same person (activity, inbox, comments, search).
type Profile = Schemas["UserProfile"];
const cache = new Map<string, Promise<Profile | null>>();

export function loadProfile(api: LoopClient, id: string, fresh = false): Promise<Profile | null> {
  if (fresh || !cache.has(id)) {
    cache.set(
      id,
      api
        .GET("/users/{user_id}", { params: { path: { user_id: id } } })
        .then(unwrap)
        .catch(() => null),
    );
  }
  return cache.get(id)!;
}

export function useProfile(id: string | null | undefined): Profile | null {
  const { api } = useApi();
  const [p, setP] = useState<Profile | null>(null);
  useEffect(() => {
    if (!id) return;
    let live = true;
    void loadProfile(api, id).then((v) => live && setP(v));
    return () => {
      live = false;
    };
  }, [api, id]);
  return p;
}

/** A video by ID: undefined while loading, null when it is gone or not for the caller. */
export function useVideo(id: string): Schemas["Video"] | null | undefined {
  const { api } = useApi();
  const [v, setV] = useState<Schemas["Video"] | null>();
  useEffect(() => {
    let live = true;
    api
      .GET("/videos/{video_id}", { params: { path: { video_id: id } } })
      .then((r) => live && setV(unwrap(r)))
      .catch(() => live && setV(null));
    return () => {
      live = false;
    };
  }, [api, id]);
  return v;
}

export type Follow = Pick<Profile, "viewer_follows" | "viewer_requested">;

/** Follows or unfollows. A private account is asked first (ADR 0063), and unfollowing withdraws that. */
export async function setFollow(api: LoopClient, id: string, on: boolean): Promise<Follow> {
  const path = { params: { path: { user_id: id } } };
  const r = on ? await api.PUT("/users/{user_id}/follow", path) : await api.DELETE("/users/{user_id}/follow", path);
  unwrap(r);
  cache.delete(id);
  const requested = on && r.response.status === 202;
  return { viewer_follows: on && !requested, viewer_requested: requested };
}

export const followLabel = (f: Follow) => (f.viewer_follows ? "Following" : f.viewer_requested ? "Requested" : "Follow");

/** "@handle" once the profile has loaded. */
export function useHandle(id: string | null | undefined): string {
  const p = useProfile(id);
  return p ? `@${p.handle}` : "…";
}
