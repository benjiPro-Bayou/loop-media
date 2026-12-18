import { ProblemError, unwrap } from "@loop/api-client";
import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { useApi } from "./api";
import type { Advertiser, Stats } from "./format";

// Figures and advertisers every page shows: the KPI row and tab counts,
// and advertiser names on campaigns. Pages call refresh() after a change.
interface AdsData {
  stats: Stats | null;
  advertisers: Map<string, Advertiser>;
  error: string | null;
  refresh: () => Promise<void>;
}

const Ctx = createContext<AdsData | null>(null);

export function message(e: unknown): string {
  return e instanceof ProblemError ? (e.problem.errors?.[0]?.message ?? e.problem.detail ?? e.problem.title) : (e as Error).message;
}

const MAX_ADVERTISERS = 1000;

export function AdsDataProvider({ children }: { children: ReactNode }) {
  const api = useApi();
  const [stats, setStats] = useState<Stats | null>(null);
  const [advertisers, setAdvertisers] = useState<Map<string, Advertiser>>(new Map());
  const [error, setError] = useState<string | null>(null);
  const refresh = useCallback(async () => {
    try {
      const all = new Map<string, Advertiser>();
      let cursor: string | undefined;
      do {
        const page = unwrap(await api.GET("/ads/advertisers", { params: { query: { limit: 100, cursor } } }));
        for (const a of page.items) all.set(a.id, a);
        cursor = page.next_cursor ?? undefined;
      } while (cursor && all.size < MAX_ADVERTISERS);
      setAdvertisers(all);
      setStats(unwrap(await api.GET("/ads/stats", {})));
      setError(null);
    } catch (e) {
      setError(message(e));
    }
  }, [api]);
  useEffect(() => {
    void refresh();
  }, [refresh]);
  const value = useMemo(() => ({ stats, advertisers, error, refresh }), [stats, advertisers, error, refresh]);
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

const NONE: AdsData = { stats: null, advertisers: new Map(), error: null, refresh: async () => undefined };

/** Ads ops data; empty for advertisers on self-service, who have no provider. */
export function useAdsData(): AdsData {
  return useContext(Ctx) ?? NONE;
}
