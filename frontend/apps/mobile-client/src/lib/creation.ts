import { useSyncExternalStore } from "react";
import type { Look } from "./look";

// The clip being made: chosen sound, recorded file and camera look (filter,
// beauty, effect; ADR 0039), shared by Create, Duet, Edit and Post while
// the user moves between them. The look stays for the next clip until the
// creator resets it.
export interface Creation {
  // id is the picked sound on the server (ADR 0041); the media pipeline
  // puts its audio under the clip.
  sound: { id?: string; t: string; a: string } | null;
  uri: string | null;
  look: Look;
}
let state: Creation = { sound: null, uri: null, look: {} };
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
