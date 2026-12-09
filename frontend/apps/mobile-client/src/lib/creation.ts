import { useSyncExternalStore } from "react";

// The clip being made: chosen sound and recorded file, shared by Create,
// Edit and Post while the user moves between them.
export interface Creation {
  sound: { t: string; a: string } | null;
  uri: string | null;
}
let state: Creation = { sound: null, uri: null };
const subs = new Set<() => void>();

export function setCreation(patch: Partial<Creation>) {
  state = { ...state, ...patch };
  subs.forEach((fn) => fn());
}

export function useCreation(): Creation {
  return useSyncExternalStore(
    (fn) => {
      subs.add(fn);
      return () => subs.delete(fn);
    },
    () => state,
  );
}
