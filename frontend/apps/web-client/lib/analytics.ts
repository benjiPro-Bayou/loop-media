"use client";
import type { Schemas } from "@loop/api-client";
import { useEffect, useRef } from "react";
import { useApi } from "./api";
import { takeVideoStart } from "./videoStart";

// Creator analytics (ADR 0021). A view is reported when the viewer leaves a
// video (at least a second on screen, or the tab is hidden); the server
// counts each viewer once per video every 30 minutes.
type Source = Schemas["VideoViewRequest"]["source"];
const MIN_WATCH_MS = 1000;
const MAX_WATCH_MS = 3_600_000;

/** Reports a view for each video that was the one on screen, with time watched. */
export function useWatchTime(videoId: string | undefined, source: Source): void {
  const { api, me } = useApi();
  const since = useRef(0);
  useEffect(() => {
    if (!videoId || !me) return;
    since.current = Date.now();
    const report = () => {
      const ms = Math.min(Date.now() - since.current, MAX_WATCH_MS);
      since.current = Date.now();
      if (ms < MIN_WATCH_MS) return;
      void api.POST("/videos/{video_id}/views", { params: { path: { video_id: videoId } }, body: { source, watched_ms: ms, start_ms: takeVideoStart(videoId) } }).catch(() => undefined);
    };
    const onVisibility = () => (document.visibilityState === "hidden" ? report() : (since.current = Date.now()));
    document.addEventListener("visibilitychange", onVisibility);
    return () => {
      document.removeEventListener("visibilitychange", onVisibility);
      if (document.visibilityState !== "hidden") report();
    };
  }, [api, me, source, videoId]);
}

/** "+12.5%" against the previous period, or null when there is nothing to compare. */
export function change(value: number, previous: number): { text: string; up: boolean } | null {
  if (previous === 0) return value === 0 ? null : { text: "new", up: true };
  const pct = ((value - previous) / previous) * 100;
  return { text: `${pct >= 0 ? "+" : "−"}${Math.abs(pct).toFixed(1)}%`, up: pct >= 0 };
}

export function compact(n: number): string {
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(n >= 10_000_000 ? 0 : 1)}M`;
  if (n >= 10_000) return `${Math.round(n / 1000)}K`;
  if (n >= 1000) return `${(n / 1000).toFixed(1)}K`;
  return String(n);
}

export function watchTime(ms: number): string {
  const s = Math.round(ms / 1000);
  return s >= 60 ? `${Math.floor(s / 60)}m ${s % 60}s` : `${s}s`;
}
