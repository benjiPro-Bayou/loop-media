import { unwrap, type LoopClient } from "@loop/api-client";
import { useSyncExternalStore } from "react";

// Likes, saves, follows and blocks are stored by core-api; this store is
// the app's cache of the caller's own state, so every screen agrees and a
// tap shows at once. A toggle updates the cache, sends PUT or DELETE, and
// puts the old state back if the server refuses. Screens seed the cache
// from /videos/{id}/stats and /users/{id}. Following a private account
// asks it first (ADR 0063): "request" holds those still waiting. "Not interested" (hide) stays
// on the device. "notify" is the bell on the profile of someone you follow
// (ADR 0067). Ids that are not UUIDs are sample content in test builds
// and are never sent.
type Kind = "like" | "save" | "repost" | "follow" | "request" | "notify" | "block" | "hide";
const sets: Record<Kind, Set<string>> = { like: new Set(), save: new Set(), repost: new Set(), follow: new Set(), request: new Set(), notify: new Set(), hide: new Set(), block: new Set() };
/** Private accounts seen so far, so a tap on Follow shows "Requested" at once. */
const privateAccounts = new Set<string>();
const subs = new Set<() => void>();
let version = 0;
let client: LoopClient | null = null;
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

function emit() {
  version++;
  subs.forEach((fn) => fn());
}

function set(kind: Kind, id: string, on: boolean) {
  if (sets[kind].has(id) === on) return false;
  if (on) sets[kind].add(id);
  else sets[kind].delete(id);
  return true;
}

/** Called by ApiProvider so toggles reach the signed-in user's account. */
export function bindEngagementApi(api: LoopClient | null) {
  client = api;
  for (const k of Object.keys(sets) as Kind[]) sets[k].clear();
  privateAccounts.clear();
  emit();
}

/** Records the server's state without sending anything. */
export function seed(kind: Kind, id: string, on: boolean) {
  if (set(kind, id, on)) emit();
}

/** Records whether the caller follows, or asked to follow, a user. */
export function seedFollow(id: string, p: { viewer_follows: boolean; viewer_requested?: boolean; private_account?: boolean; viewer_notified?: boolean }) {
  if (p.private_account) privateAccounts.add(id);
  else privateAccounts.delete(id);
  if (setFollow(id, p.viewer_follows ? "following" : p.viewer_requested ? "requested" : "none")) emit();
  if (set("notify", id, !!p.viewer_notified)) emit();
}

export type FollowState = "none" | "requested" | "following";
const followState = (id: string): FollowState => (sets.follow.has(id) ? "following" : sets.request.has(id) ? "requested" : "none");
function setFollow(id: string, s: FollowState) {
  const a = set("follow", id, s === "following");
  // The bell goes with the follow, as on the server.
  if (s !== "following") set("notify", id, false);
  return set("request", id, s === "requested") || a;
}

/** Follows or unfollows; asks a private account, or withdraws the request. */
async function toggleFollow(id: string, on?: boolean): Promise<boolean> {
  const was = followState(id);
  const bell = sets.notify.has(id);
  const next = on ?? was === "none";
  if (next === (was !== "none")) return true;
  setFollow(id, !next ? "none" : privateAccounts.has(id) ? "requested" : "following");
  emit();
  if (!client || !UUID.test(id)) return true;
  const path = { params: { path: { user_id: id } } };
  try {
    const r = next ? await client.PUT("/users/{user_id}/follow", path) : await client.DELETE("/users/{user_id}/follow", path);
    unwrap(r);
    if (next && setFollow(id, r.response.status === 202 ? "requested" : "following")) emit();
    return true;
  } catch {
    setFollow(id, was);
    set("notify", id, bell);
    emit();
    return false;
  }
}

async function send(api: LoopClient, kind: Exclude<Kind, "hide" | "follow" | "request">, id: string, on: boolean) {
  const video = { params: { path: { video_id: id } } };
  const user = { params: { path: { user_id: id } } };
  switch (kind) {
    case "like":
      return unwrap(on ? await api.PUT("/videos/{video_id}/like", video) : await api.DELETE("/videos/{video_id}/like", video));
    case "save":
      return unwrap(on ? await api.PUT("/videos/{video_id}/save", video) : await api.DELETE("/videos/{video_id}/save", video));
    case "repost":
      return unwrap(on ? await api.PUT("/videos/{video_id}/repost", video) : await api.DELETE("/videos/{video_id}/repost", video));
    case "notify":
      return unwrap(on ? await api.PUT("/users/{user_id}/post-notifications", user) : await api.DELETE("/users/{user_id}/post-notifications", user));
    case "block":
      return unwrap(on ? await api.PUT("/users/{user_id}/block", user) : await api.DELETE("/users/{user_id}/block", user));
  }
}

/** Flips (or sets) one item. Resolves false if the server refused. */
export async function toggle(kind: Exclude<Kind, "request">, id: string, on?: boolean): Promise<boolean> {
  if (kind === "follow") return toggleFollow(id, on);
  const next = on ?? !sets[kind].has(id);
  if (!set(kind, id, next)) return true;
  // Blocking someone also ends following them, as on the server.
  const was = followState(id);
  if (kind === "block" && next) setFollow(id, "none");
  emit();
  if (kind === "hide" || !client || !UUID.test(id)) return true;
  try {
    await send(client, kind, id, next);
    return true;
  } catch {
    set(kind, id, !next);
    if (kind === "block" && next) setFollow(id, was);
    emit();
    return false;
  }
}

export function useEngagement() {
  useSyncExternalStore(
    (fn) => {
      subs.add(fn);
      return () => subs.delete(fn);
    },
    () => version,
  );
  return {
    has: (kind: Kind, id: string) => sets[kind].has(id),
    followState,
    toggle,
  };
}
