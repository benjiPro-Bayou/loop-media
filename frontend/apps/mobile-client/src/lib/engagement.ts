import { useSyncExternalStore } from "react";

// Likes, saves, follows and "not interested" for this session. They stay
// on the device until the engagement API (sprint S6) stores them; then
// these calls become API requests with Idempotency-Key and this store
// becomes a cache.
type Kind = "like" | "save" | "follow" | "hide" | "block";
const sets: Record<Kind, Set<string>> = { like: new Set(), save: new Set(), follow: new Set(), hide: new Set(), block: new Set() };
const subs = new Set<() => void>();
let version = 0;

function emit() {
  version++;
  subs.forEach((fn) => fn());
}

export function toggle(kind: Kind, id: string, on?: boolean) {
  const s = sets[kind];
  const next = on ?? !s.has(id);
  if (next) s.add(id);
  else s.delete(id);
  emit();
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
    toggle,
  };
}
