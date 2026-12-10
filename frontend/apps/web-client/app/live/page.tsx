"use client";
import { unwrap, type Schemas } from "@loop/api-client";
import { formatCount, Icon, ProblemNotice } from "@loop/ui";
import Link from "next/link";
import { useEffect, useState } from "react";
import { AppShell } from "@/components/AppShell";
import { useApi } from "@/lib/api";

// Streams LIVE now, most viewers first; each opens W7 LIVE. Refreshes
// every 15 s (no realtime channel yet).
export default function LiveListPage() {
  const { api } = useApi();
  const [items, setItems] = useState<Schemas["LiveStream"][] | null>(null);
  const [error, setError] = useState<Error | null>(null);
  useEffect(() => {
    const load = () =>
      api
        .GET("/live/streams", { params: { query: { limit: 50 } } })
        .then((r) => {
          setItems(unwrap(r).items.sort((a, b) => b.viewers - a.viewers));
          setError(null);
        })
        .catch((e: Error) => setError(e));
    void load();
    const t = setInterval(load, 15_000);
    return () => clearInterval(t);
  }, [api]);
  return (
    <AppShell>
      <div className="live-list">
        <h1 className="live-h1">LIVE now</h1>
        {error ? <ProblemNotice title="Could not load LIVE streams" detail={error.message} /> : null}
        {items && items.length === 0 ? <p className="muted">No one is LIVE right now. Check back soon.</p> : null}
        <ul className="live-grid">
          {items?.map((s) => (
            <li key={s.id}>
              <Link href={`/live/${s.id}`} className="live-card">
                <span className="live-card-media" aria-hidden>
                  <span className="live-badge">LIVE</span>
                  <span className="live-chip">
                    <Icon name="visibility" size={14} /> {formatCount(s.viewers)}
                  </span>
                </span>
                <strong>{s.title}</strong>
                {s.topic ? <span className="muted small">{s.topic}</span> : null}
              </Link>
            </li>
          ))}
        </ul>
      </div>
    </AppShell>
  );
}
