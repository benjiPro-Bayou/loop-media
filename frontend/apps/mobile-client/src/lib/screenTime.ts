import { unwrap, type LoopClient, type Schemas } from "@loop/api-client";
import { useEffect, useSyncExternalStore } from "react";
import { AppState } from "react-native";
import { useApi } from "./api";
import { read, write } from "./prefs";

// Screen time (ADR 0042): the app counts its time in the foreground per
// UTC day and reports the running total; the server keeps the largest
// total per day, so repeated or late reports are harmless.
export type ScreenTime = Schemas["ScreenTime"];

const KEY = "screen.today";
const TICK_MS = 15_000;
const REPORT_MS = 60_000;

interface Today {
  day: string; // YYYY-MM-DD, UTC
  seconds: number;
}
const utcDay = (d = new Date()) => d.toISOString().slice(0, 10);

let today: Today = { day: utcDay(), seconds: 0 };
const subs = new Set<() => void>();
function set(t: Today) {
  today = t;
  subs.forEach((f) => f());
}

/** Seconds in the app today (UTC), on this phone. */
export function useTodaySeconds(): number {
  return useSyncExternalStore(
    (f) => {
      subs.add(f);
      return () => subs.delete(f);
    },
    () => today.seconds,
  );
}

function report(api: LoopClient, t: Today) {
  if (t.seconds <= 0) return;
  void api.PUT("/wellbeing/usage/{day}", { params: { path: { day: t.day } }, body: { seconds: Math.min(86400, Math.round(t.seconds)) } }).catch(() => undefined);
}

/** Counts foreground time and reports it; mount once for signed-in users. */
export function useScreenTimeReporter() {
  const { api } = useApi();
  useEffect(() => {
    let live = true;
    let last = AppState.currentState === "active" ? Date.now() : 0;
    void read<Today>(KEY).then((saved) => {
      if (live && saved && saved.day === utcDay() && saved.seconds > today.seconds) set(saved);
    });
    const count = () => {
      if (!last) return;
      const now = Date.now();
      const day = utcDay();
      if (day !== today.day) {
        report(api, today);
        set({ day, seconds: 0 });
      }
      set({ day, seconds: today.seconds + (now - last) / 1000 });
      last = now;
      void write(KEY, today);
    };
    const tick = setInterval(count, TICK_MS);
    const send = setInterval(() => report(api, today), REPORT_MS);
    const sub = AppState.addEventListener("change", (s) => {
      if (s === "active") {
        last = Date.now();
        return;
      }
      count();
      last = 0;
      report(api, today);
    });
    return () => {
      live = false;
      count();
      clearInterval(tick);
      clearInterval(send);
      sub.remove();
    };
  }, [api]);
}

/** Formats seconds as "1h 12m" or "35m". */
export function duration(seconds: number): string {
  const m = Math.round(seconds / 60);
  return m >= 60 ? `${Math.floor(m / 60)}h ${m % 60}m` : `${m}m`;
}
