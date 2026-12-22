import { useSyncExternalStore } from "react";

// How fast videos play (ADR 0067). It applies to every video until the
// viewer changes it or closes the app.
export const SPEEDS = [0.5, 1, 1.5, 2] as const;
let speed = 1;
const subs = new Set<() => void>();

/** Goes to the next speed, and from the fastest back to the slowest. */
export function nextPlaybackSpeed() {
  speed = SPEEDS[(SPEEDS.findIndex((s) => s === speed) + 1) % SPEEDS.length]!;
  subs.forEach((fn) => fn());
}

export function usePlaybackSpeed(): number {
  return useSyncExternalStore(
    (fn) => {
      subs.add(fn);
      return () => subs.delete(fn);
    },
    () => speed,
    () => speed,
  );
}
