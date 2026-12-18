import { unwrap, type Schemas } from "@loop/api-client";
import { useEffect, useRef, useState } from "react";
import { useApi } from "./api";
import { takeVideoStart } from "./videoStart";

// Creator analytics (ADR 0021). The app reports a view when the viewer
// leaves a video (at least a second on screen) and a profile view when a
// profile opens; the server counts each once per 30 minutes.
export type CreatorAnalytics = Schemas["CreatorAnalytics"];
type Source = Schemas["VideoViewRequest"]["source"];
const MIN_WATCH_MS = 1000;

/** Reports a view for each video that was the active one, with time on screen. */
export function useWatchTime(activeId: string | null, source: Source): void {
  const { api, me } = useApi();
  const current = useRef<{ id: string; since: number } | null>(null);
  useEffect(() => {
    const report = () => {
      const c = current.current;
      if (!c || !me) return;
      const ms = Math.min(Date.now() - c.since, 3_600_000);
      if (ms >= MIN_WATCH_MS) {
        void api.POST("/videos/{video_id}/views", { params: { path: { video_id: c.id } }, body: { source, watched_ms: ms, start_ms: takeVideoStart(c.id) } }).catch(() => undefined);
      }
    };
    report();
    current.current = activeId ? { id: activeId, since: Date.now() } : null;
    return undefined;
  }, [activeId, api, me, source]);
  useEffect(
    () => () => {
      const c = current.current;
      if (!c) return;
      const ms = Math.min(Date.now() - c.since, 3_600_000);
      if (ms >= MIN_WATCH_MS) void api.POST("/videos/{video_id}/views", { params: { path: { video_id: c.id } }, body: { source, watched_ms: ms, start_ms: takeVideoStart(c.id) } }).catch(() => undefined);
    },
    [api, source],
  );
}

/** Counts a profile view once per mount. */
export function useProfileView(userId: string | undefined): void {
  const { api, me } = useApi();
  useEffect(() => {
    if (!userId || !me || userId === me.id || !/^[0-9a-f-]{36}$/i.test(userId)) return;
    void api.POST("/users/{user_id}/profile-views", { params: { path: { user_id: userId } } }).catch(() => undefined);
  }, [api, me, userId]);
}

/** The signed-in creator's figures for the last `days` days. */
export function useCreatorAnalytics(days: 7 | 28 | 60): { data: CreatorAnalytics | null; error: string | null } {
  const { api, me } = useApi();
  const [data, setData] = useState<CreatorAnalytics | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    if (!me) return;
    let live = true;
    api
      .GET("/analytics/overview", { params: { query: { days } } })
      .then((r) => live && (setData(unwrap(r)), setError(null)))
      .catch((e: Error) => live && setError(e.message));
    return () => {
      live = false;
    };
  }, [api, me, days]);
  return { data, error };
}

/** "+12.5%" against the previous period, or null when there is nothing to compare. */
export function change(value: number, previous: number): { text: string; up: boolean } | null {
  if (previous === 0) return value === 0 ? null : { text: "new", up: true };
  const pct = ((value - previous) / previous) * 100;
  return { text: `${pct >= 0 ? "+" : "−"}${Math.abs(pct).toFixed(1)}%`, up: pct >= 0 };
}
