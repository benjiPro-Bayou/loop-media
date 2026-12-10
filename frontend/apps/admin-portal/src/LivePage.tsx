import { idempotencyKey, unwrap, type Schemas } from "@loop/api-client";
import { Icon } from "@loop/ui";
import { age, OpsAvatar, OpsNotice } from "@loop/ui/ops";
import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { useApi } from "./api";
import { when } from "./format";
import { AdminShell } from "./Shell";

// Admin 06 LIVE monitor: every stream that is LIVE now as a tile (viewers,
// creator, title, time on air) with Watch and End, and a side panel with
// the live count, streams ended by moderators in the last hour and the
// latest stops. End stops the stream at the media server and refuses its
// key (audited; step-up MFA). The design's risk score, flags, "Warn" and
// region filter need services that are not in scope yet (ADR 0020), so they
// are not shown. Refreshes every 15 s.
type Stream = Schemas["LiveStream"];
type Monitor = Schemas["LiveMonitor"];
type Profile = Schemas["UserProfile"];
type Sort = "viewers" | "newest";

export function LivePage() {
  const api = useApi();
  const [streams, setStreams] = useState<Stream[] | null>(null);
  const [monitor, setMonitor] = useState<Monitor | null>(null);
  const [people, setPeople] = useState<Record<string, Profile>>({});
  const [sort, setSort] = useState<Sort>("viewers");
  const [error, setError] = useState<string | null>(null);
  const known = useRef(new Set<string>());

  const load = useCallback(async () => {
    try {
      const [list, mon] = await Promise.all([api.GET("/live/streams", { params: { query: { limit: 100 } } }), api.GET("/moderation/live")]);
      const items = unwrap(list).items;
      const m = unwrap(mon);
      setStreams(items);
      setMonitor(m);
      setError(null);
      const missing = [...new Set([...items, ...m.recent_stops].map((s) => s.creator_id))].filter((id) => !known.current.has(id));
      missing.forEach((id) => known.current.add(id));
      const found = await Promise.all(missing.map((id) => api.GET("/users/{user_id}", { params: { path: { user_id: id } } })));
      const add: Record<string, Profile> = {};
      for (const r of found) if (r.data) add[r.data.id] = r.data;
      if (Object.keys(add).length) setPeople((p) => ({ ...p, ...add }));
    } catch (e) {
      setError((e as Error).message);
    }
  }, [api]);
  useEffect(() => {
    void load();
    const t = setInterval(() => void load(), 15_000);
    return () => clearInterval(t);
  }, [load]);

  const sorted = [...(streams ?? [])].sort((a, b) =>
    sort === "viewers" ? b.viewers - a.viewers : (b.started_at ?? "").localeCompare(a.started_at ?? ""),
  );
  const handle = (id: string) => (people[id] ? `@${people[id].handle}` : "Creator");

  return (
    <AdminShell
      crumb="Monitor"
      title="LIVE monitor"
      actions={
        <label className="ad-sort">
          <span className="ad-sr">Sort streams</span>
          <select className="op-input" value={sort} onChange={(e) => setSort(e.target.value as Sort)}>
            <option value="viewers">Sort: Viewers ↓</option>
            <option value="newest">Sort: Newest</option>
          </select>
        </label>
      }
    >
      {error ? <OpsNotice>Could not load LIVE streams: {error}</OpsNotice> : null}
      <div className="op-grid ad-live">
        <section aria-label="Streams live now">
          {streams && sorted.length === 0 ? <p className="op-mu">No one is LIVE right now.</p> : null}
          <ul className="ad-tiles">
            {sorted.map((s) => (
              <LiveTile key={s.id} stream={s} creator={people[s.creator_id]} onStopped={() => void load()} />
            ))}
          </ul>
        </section>
        <aside className="op-card ad-feed" aria-labelledby="feed-h">
          <div className="op-row ad-feed-head">
            <h2 id="feed-h" className="op-h2">
              Moderator stops
            </h2>
            <div className="op-grow" />
            <span className="ad-streaming op-mono">auto-refresh 15s</span>
          </div>
          <div className="ad-feed-kpis">
            <div>
              <span className="op-mu">Streams live</span>
              <strong className="op-num">{monitor ? monitor.live.toLocaleString() : "–"}</strong>
            </div>
            <div>
              <span className="op-mu">Ended by mods · 1h</span>
              <strong className="op-num">{monitor ? monitor.stopped_last_hour.toLocaleString() : "–"}</strong>
            </div>
          </div>
          {monitor && monitor.recent_stops.length === 0 ? <p className="op-mu ad-feed-empty">No streams stopped in the last 24 hours.</p> : null}
          <ol className="ad-feed-list">
            {monitor?.recent_stops.map((s) => (
              <li key={s.id}>
                <Icon name="block" size={18} />
                <div className="op-grow">
                  <strong>{handle(s.creator_id)}</strong> · {s.title}
                  <div className="op-mu">{s.stop_reason}</div>
                </div>
                {s.ended_at ? (
                  <time className="op-mono op-mu" dateTime={s.ended_at} title={when(s.ended_at)}>
                    {age(s.ended_at)}
                  </time>
                ) : null}
              </li>
            ))}
          </ol>
        </aside>
      </div>
    </AdminShell>
  );
}

function LiveTile({ stream, creator, onStopped }: { stream: Stream; creator?: Profile; onStopped: () => void }) {
  const api = useApi();
  const [watching, setWatching] = useState(false);
  const [ending, setEnding] = useState(false);
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const name = creator ? `@${creator.handle}` : "Creator";
  const stop = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      unwrap(
        await api.POST("/moderation/live/{stream_id}/stop", {
          params: { path: { stream_id: stream.id }, header: { "Idempotency-Key": idempotencyKey() } },
          body: { reason: reason.trim() },
        }),
      );
      onStopped();
    } catch (err) {
      setError((err as Error).message);
      setBusy(false);
    }
  };
  return (
    <li className="op-card ad-tile">
      <div className="ad-tile-media">
        {watching && stream.playback ? (
          <LivePlayer url={stream.playback.hls_url} label={`LIVE stream by ${name}`} />
        ) : (
          <div className="ad-tile-poster" aria-hidden>
            <OpsAvatar name={creator?.display_name ?? "?"} />
          </div>
        )}
        <div className="ad-tile-top">
          <span className="ad-live-badge">LIVE</span>
          <span className="ad-tile-chip op-mono">
            <Icon name="visibility" size={14} /> {stream.viewers.toLocaleString()}
          </span>
        </div>
        {stream.topic ? <span className="ad-tile-flag">{stream.topic}</span> : null}
      </div>
      <div className="ad-tile-body">
        <strong className="ad-tile-name">{name}</strong>
        <span className="op-mu ad-tile-title">
          {stream.title}
          {stream.started_at ? ` · ${age(stream.started_at)} on air` : ""}
        </span>
        {ending ? (
          <form className="ad-end" onSubmit={(e) => void stop(e)}>
            <label className="op-field">
              Reason
              <small>Recorded in the audit log.</small>
              <input className="op-input" value={reason} maxLength={500} required onChange={(e) => setReason(e.target.value)} />
            </label>
            {error ? (
              <p className="op-err" role="alert">
                {error}
              </p>
            ) : null}
            <div className="op-row">
              <button type="button" className="op-btn" onClick={() => setEnding(false)} disabled={busy}>
                Cancel
              </button>
              <button type="submit" className="op-btn" data-variant="danger" disabled={busy || !reason.trim()}>
                {busy ? "Ending…" : "End stream"}
              </button>
            </div>
          </form>
        ) : (
          <div className="op-row">
            <button type="button" className="op-btn op-grow" aria-pressed={watching} onClick={() => setWatching((w) => !w)}>
              {watching ? "Stop watching" : "Watch"}
            </button>
            <button type="button" className="op-btn" data-variant="danger" onClick={() => setEnding(true)}>
              End
            </button>
          </div>
        )}
      </div>
    </li>
  );
}

// Low-latency HLS preview: hls.js, or native HLS without Media Source
// Extensions. Muted with controls.
function LivePlayer({ url, label }: { url: string; label: string }) {
  const ref = useRef<HTMLVideoElement>(null);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    let destroy: (() => void) | undefined;
    let cancelled = false;
    // hls.js wherever Media Source Extensions exist: browsers' built-in
    // HLS (Chrome's newer one in particular) does not reliably play
    // low-latency HLS. Native HLS is the fallback (iOS Safari).
    void import("hls.js").then(({ default: Hls }) => {
      if (cancelled) return;
      if (!Hls.isSupported()) {
        if (el.canPlayType("application/vnd.apple.mpegurl")) el.src = url;
        else setFailed(true);
        return;
      }
      const hls = new Hls({ lowLatencyMode: true });
      hls.on(Hls.Events.ERROR, (_e, d) => d.fatal && setFailed(true));
      hls.loadSource(url);
      hls.attachMedia(el);
      destroy = () => hls.destroy();
    });
    return () => {
      cancelled = true;
      destroy?.();
      el.removeAttribute("src");
      el.load();
    };
  }, [url]);
  return (
    <>
      <video ref={ref} aria-label={label} controls muted autoPlay playsInline onError={() => setFailed(true)} />
      {failed ? <p className="ad-player-note">This stream could not be played here.</p> : null}
    </>
  );
}
