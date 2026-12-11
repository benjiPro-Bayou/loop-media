import { unwrap, type Schemas } from "@loop/api-client";
import { Icon } from "@loop/ui";
import { age, navigate, OpsLink, OpsNotice, useLocation } from "@loop/ui/ops";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { useApi } from "./api";
import { Player } from "./Player";
import { POLICY_REASONS, shortId, STRIKE_REASONS, VIDEO_STATE_LABEL } from "./format";
import { AdminShell } from "./Shell";

// Admin 09 Content, Videos tab: every video in any state, newest first,
// searchable by ID or caption and filtered by state, with creator, views
// (last 90 days) and reports. Take down or restore with a reason (audited,
// step-up MFA). The design's comments, sounds, hashtags, LIVE replays and
// featured tabs, ML labels, distribution and bulk actions wait for those
// features (ADR 0022 OQ-U5).
type Row = Schemas["AdminVideo"];
type State = Schemas["VideoState"];
const STATES: State[] = ["published", "processing", "uploaded", "awaiting_upload", "rejected", "removed"];

export function ContentPage() {
  const api = useApi();
  const { query } = useLocation();
  const q = query.get("q") ?? "";
  const state = STATES.find((s) => s === query.get("state"));
  const [draft, setDraft] = useState(q);
  const [items, setItems] = useState<Row[]>([]);
  const [cursor, setCursor] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [open, setOpen] = useState<string | null>(null);
  const [done, setDone] = useState<string | null>(null);

  const load = useCallback(
    async (from?: string) => {
      setLoading(true);
      setError(null);
      try {
        const page = unwrap(
          await api.GET("/admin/videos", {
            params: { query: { limit: 30, ...(q ? { q } : {}), ...(state ? { state } : {}), ...(from ? { cursor: from } : {}) } },
          }),
        );
        setItems((prev) => (from ? [...prev, ...page.items] : page.items));
        setCursor(page.next_cursor);
      } catch (e) {
        setError((e as Error).message);
      } finally {
        setLoading(false);
      }
    },
    [api, q, state],
  );
  useEffect(() => {
    void load();
  }, [load]);
  useEffect(() => setDraft(q), [q]);

  const go = (nq: string, ns?: State) => {
    const p = new URLSearchParams();
    if (nq) p.set("q", nq);
    if (ns) p.set("state", ns);
    navigate(p.size ? `/content?${p}` : "/content");
  };
  const search = (e: FormEvent) => {
    e.preventDefault();
    go(draft.trim(), state);
  };
  const selected = items.find((r) => r.video.id === open);
  return (
    <AdminShell
      crumb="Manage"
      title="Content"
      actions={
        <form role="search" className="ad-search" onSubmit={search}>
          <Icon name="search" size={18} />
          <label className="ad-sr" htmlFor="video-q">
            Search videos
          </label>
          <input id="video-q" className="op-input" placeholder="Video ID or caption" value={draft} maxLength={100} onChange={(e) => setDraft(e.target.value)} />
        </form>
      }
    >
      <div className="op-row ad-toolbar">
        <label className="op-field ad-inline">
          Status
          <select className="op-input" value={state ?? ""} onChange={(e) => go(q, (e.target.value || undefined) as State | undefined)}>
            <option value="">Any</option>
            {STATES.map((s) => (
              <option key={s} value={s}>
                {VIDEO_STATE_LABEL[s]}
              </option>
            ))}
          </select>
        </label>
      </div>
      {error ? <OpsNotice>Could not load videos: {error}</OpsNotice> : null}
      {done ? <OpsNotice tone="ok">{done}</OpsNotice> : null}
      {selected ? (
        <VideoPanel
          row={selected}
          onClose={() => setOpen(null)}
          onDone={(v, msg) => {
            setItems((prev) => prev.map((r) => (r.video.id === v.id ? { ...r, video: v } : r)));
            setDone(msg);
            setOpen(null);
          }}
        />
      ) : null}
      <section className="op-card" aria-label="Videos">
        <div className="ad-scroll" tabIndex={0} role="group" aria-label="Table, scrolls sideways on small screens">
          <table className="op-table">
            <thead>
              <tr>
                <th scope="col">Video</th>
                <th scope="col">Creator</th>
                <th scope="col">Views</th>
                <th scope="col">Reports</th>
                <th scope="col">Status</th>
                <th scope="col">
                  <span className="ad-sr">Actions</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {items.map(({ video: v, creator_handle, views, reports }) => (
                <tr key={v.id}>
                  <td>
                    <strong className="ad-clip" style={{ display: "block" }}>
                      {v.caption || "Untitled video"}
                    </strong>
                    <span className="op-mono op-mu">
                      {shortId("V", v.id)} · {age(v.created_at)}
                    </span>
                  </td>
                  <td className="ad-rowlink">
                    <OpsLink to={`/users/${v.creator_id}`}>{creator_handle ? `@${creator_handle}` : shortId("U", v.creator_id)}</OpsLink>
                  </td>
                  <td className="op-num">{views.toLocaleString()}</td>
                  <td className="op-num">{reports.toLocaleString()}</td>
                  <td>
                    <span className="op-pill" data-tone={v.state === "published" ? "ok" : v.state === "removed" || v.state === "rejected" ? "bad" : "warn"}>
                      {VIDEO_STATE_LABEL[v.state]}
                    </span>
                  </td>
                  <td>
                    <button
                      type="button"
                      className="op-btn"
                      aria-label={`Review ${v.caption || shortId("V", v.id)}`}
                      onClick={() => {
                        setDone(null);
                        setOpen(v.id);
                      }}
                    >
                      <Icon name="play_circle" size={18} />
                      Review
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {!loading && items.length === 0 && !error ? <p className="op-empty">No videos match.</p> : null}
        {loading ? (
          <p className="op-empty" aria-busy="true">
            Loading…
          </p>
        ) : null}
        {cursor && !loading ? (
          <div className="op-row" style={{ padding: 12, justifyContent: "center" }}>
            <button type="button" className="op-btn" onClick={() => void load(cursor)}>
              Load more
            </button>
          </div>
        ) : null}
      </section>
    </AdminShell>
  );
}

function VideoPanel({ row, onClose, onDone }: { row: Row; onClose: () => void; onDone: (v: Schemas["Video"], msg: string) => void }) {
  const api = useApi();
  const v = row.video;
  const removed = v.state === "removed";
  const [reason, setReason] = useState<string>(removed ? "" : POLICY_REASONS[0]);
  // A strike by default for the gravest reasons (ADR 0022, OQ-U2); three in 90 days suspend for 7 days.
  const [strike, setStrike] = useState<boolean>(!removed && STRIKE_REASONS.has(POLICY_REASONS[0]));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const params = { path: { video_id: v.id } };
      const next = removed
        ? unwrap(await api.POST("/admin/videos/{video_id}/restoration", { params, body: { reason: reason.trim() } }))
        : unwrap(await api.PUT("/admin/videos/{video_id}/removal", { params, body: { reason: reason.trim(), strike } }));
      onDone(
        next,
        removed
          ? "Video restored · any strike it gave no longer counts · recorded in the audit trail."
          : `Video taken down${strike ? " · strike added" : ""} · recorded in the audit trail.`,
      );
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <section className="op-card op-card-pad ad-vpanel" aria-labelledby="vp-h">
      <div className="ad-player">{v.playback ? <Player playback={v.playback} label="Video under review" /> : <p className="ad-player-empty">No playable rendition ({VIDEO_STATE_LABEL[v.state]}).</p>}</div>
      <form className="ad-vform" onSubmit={(e) => void submit(e)}>
        <h2 id="vp-h" className="op-h2">
          {v.caption || "Untitled video"}
        </h2>
        <p className="op-mono op-mu" style={{ margin: 0 }}>
          {v.id}
        </p>
        <p style={{ margin: 0 }}>
          {VIDEO_STATE_LABEL[v.state]} · {row.views.toLocaleString()} views (90 days) · {row.reports.toLocaleString()} reports
        </p>
        {v.state === "published" || removed ? (
          <>
            <label className="op-field">
              Reason
              {removed ? (
                <input className="op-input" required maxLength={80} value={reason} placeholder="For example: Appeal upheld" onChange={(e) => setReason(e.target.value)} />
              ) : (
                <select
                  className="op-input"
                  value={reason}
                  onChange={(e) => {
                    setReason(e.target.value);
                    setStrike(STRIKE_REASONS.has(e.target.value));
                  }}
                >
                  {POLICY_REASONS.map((r) => (
                    <option key={r}>{r}</option>
                  ))}
                </select>
              )}
            </label>
            {removed ? null : (
              <label className="ad-check">
                <input type="checkbox" checked={strike} onChange={(e) => setStrike(e.target.checked)} />
                Add a strike to the creator (3 in 90 days suspend the account for 7 days)
              </label>
            )}
            {error ? (
              <p className="op-err" role="alert">
                {error}
              </p>
            ) : null}
            <div className="op-row">
              <button type="submit" className="op-btn" data-variant={removed ? "ink" : "danger"} disabled={busy || !reason.trim()}>
                {busy ? "Saving…" : removed ? "Restore video" : "Take down"}
              </button>
              <button type="button" className="op-btn" onClick={onClose}>
                Close
              </button>
            </div>
          </>
        ) : (
          <div className="op-row">
            <p className="op-mu" style={{ margin: 0 }}>
              Only published or removed videos can be acted on.
            </p>
            <button type="button" className="op-btn" onClick={onClose}>
              Close
            </button>
          </div>
        )}
      </form>
    </section>
  );
}
