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

/** "@handle" once the profile has loaded. */
export function useHandle(id: string | null | undefined): string {
  const p = useProfile(id);
  return p ? `@${p.handle}` : "…";
}
