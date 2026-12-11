import { idempotencyKey, unwrap, type Schemas } from "@loop/api-client";
import { age, navigate, OpsLink, OpsNotice, useLocation } from "@loop/ui/ops";
import { useCallback, useEffect, useState } from "react";
import { useApi } from "./api";
import { Player } from "./Player";
import { minutes, shortId, standingText, when } from "./format";
import { AdminShell } from "./Shell";
import { onTabListKeyDown } from "@loop/ui";

// Admin 04 Appeals (ADR 0023): the queue on the left (pending, escalated,
// decided, the caller's own decisions), the selected appeal on the right
// with the removed video or account, the creator's statement and the
// second review: overturn (restore or reinstate), uphold, or escalate to
// the policy team. The moderator who took the action cannot decide. The
// design's "restore + 18+ label" waits for age-restricted content (OQ-AP3, ADR 0023).
type Appeal = Schemas["Appeal"];
type Tab = "pending" | "escalated" | "upheld" | "overturned" | "mine";
const TABS: { key: Tab; label: string }[] = [
  { key: "pending", label: "Pending" },
  { key: "escalated", label: "Escalated" },
  { key: "upheld", label: "Upheld" },
  { key: "overturned", label: "Overturned" },
  { key: "mine", label: "Mine" },
];
const ACTION_TEXT: Record<Appeal["original_action"], string> = {
  removed: "Video removed",
  restricted: "Account restricted",
  suspended: "Account suspended",
  banned: "Account banned",
};
const STATUS_TONE: Record<Appeal["status"], string> = { pending: "warn", escalated: "warn", upheld: "bad", overturned: "ok" };
const STATUS_TEXT: Record<Appeal["status"], string> = { pending: "Pending", escalated: "Escalated", upheld: "Upheld", overturned: "Overturned" };

export function AppealsPage() {
  const api = useApi();
  const { query } = useLocation();
  const tab = (TABS.find((t) => t.key === query.get("tab"))?.key ?? "pending") as Tab;
  const selected = query.get("id");
  const [items, setItems] = useState<Appeal[]>([]);
  const [cursor, setCursor] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [stats, setStats] = useState<Schemas["AppealStats"] | null>(null);

  const load = useCallback(
    async (from?: string) => {
      setLoading(true);
      setError(null);
      try {
        const page = unwrap(
          await api.GET("/moderation/appeals", {
            params: { query: { limit: 50, ...(tab === "mine" ? { mine: true } : { status: tab }), ...(from ? { cursor: from } : {}) } },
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
    [api, tab],
  );
  const loadStats = useCallback(() => void api.GET("/moderation/appeals/stats").then((r) => r.data && setStats(r.data)), [api]);
  useEffect(() => {
    void load();
  }, [load]);
  useEffect(loadStats, [loadStats]);

  const open = (id: string) => navigate(`/appeals?${new URLSearchParams({ ...(tab !== "pending" ? { tab } : {}), id })}`);
  const current = selected ?? items[0]?.id ?? null;
  return (
    <AdminShell crumb="Trust & Safety" title="Appeals">
      {error ? <OpsNotice>Could not load appeals: {error}</OpsNotice> : null}
      <div className="op-grid ad-appeals">
        <section className="op-card ad-aqueue" aria-label="Appeals queue">
          <div className="op-row ad-tabs ad-aqueue-tabs" role="tablist" onKeyDown={onTabListKeyDown} aria-label="Appeal status">
            {TABS.map((t) => (
              <OpsLink key={t.key} to={t.key === "pending" ? "/appeals" : `/appeals?tab=${t.key}`} role="tab" aria-selected={t.key === tab} tabIndex={t.key === tab ? 0 : -1} className="ad-tab">
                {t.label}
                {t.key === "pending" && stats ? <span className="ad-count">{stats.pending}</span> : null}
                {t.key === "escalated" && stats ? <span className="ad-count">{stats.escalated}</span> : null}
              </OpsLink>
            ))}
          </div>
          <ul className="ad-alist">
            {items.map((a) => (
              <li key={a.id}>
                <button type="button" className="ad-aitem" aria-current={a.id === current || undefined} onClick={() => open(a.id)}>
                  <span className="op-row" style={{ justifyContent: "space-between" }}>
                    <strong>{ACTION_TEXT[a.original_action]}</strong>
                    <span className="op-mono op-mu">{age(a.created_at)}</span>
                  </span>
                  <span className="op-mu">{a.original_reason}</span>
                  <span className="ad-clip">“{a.statement}”</span>
                </button>
              </li>
            ))}
          </ul>
          {!loading && items.length === 0 && !error ? <p className="op-empty">No appeals here.</p> : null}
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
        <div className="ad-adetail">
          {current ? (
            <AppealDetail
              key={current}
              id={current}
              onDecided={() => {
                void load();
                loadStats();
              }}
            />
          ) : (
            <section className="op-card op-card-pad">
              <p className="op-mu" style={{ margin: 0 }}>
                Select an appeal to review it.
              </p>
            </section>
          )}
          {stats ? (
            <section className="op-card op-card-pad ad-astats" aria-label="Appeals in the last 30 days">
              <div>
                <span className="op-mu">Overturn rate · 30d</span>
                <strong>{stats.decided_30d ? `${((stats.overturned_30d / stats.decided_30d) * 100).toFixed(1)}%` : "—"}</strong>
              </div>
              <div>
                <span className="op-mu">Median decision time</span>
                <strong>{minutes(stats.median_minutes_to_decision_30d)}</strong>
              </div>
              <div>
                <span className="op-mu">Decided · 30d</span>
                <strong>{stats.decided_30d.toLocaleString()}</strong>
              </div>
              <div>
                <span className="op-mu">Escalated</span>
                <strong>{stats.escalated.toLocaleString()}</strong>
              </div>
            </section>
          ) : null}
        </div>
      </div>
    </AdminShell>
  );
}

function AppealDetail({ id, onDecided }: { id: string; onDecided: () => void }) {
  const api = useApi();
  const [d, setD] = useState<Schemas["AppealDetail"] | null>(null);
  const [user, setUser] = useState<Schemas["AdminUserDetail"] | null>(null);
  const [video, setVideo] = useState<Schemas["AdminVideo"] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);

  useEffect(() => {
    api
      .GET("/moderation/appeals/{appeal_id}", { params: { path: { appeal_id: id } } })
      .then((r) => {
        const x = unwrap(r);
        setD(x);
        void api.GET("/admin/users/{user_id}", { params: { path: { user_id: x.appeal.appellant_id } } }).then((u) => u.data && setUser(u.data));
        if (x.appeal.target_type === "video")
          void api.GET("/admin/videos", { params: { query: { q: x.appeal.target_id, limit: 1 } } }).then((v) => v.data && setVideo(v.data.items[0] ?? null));
      })
      .catch((e: Error) => setError(e.message));
  }, [api, id]);

  if (error) return <OpsNotice>Could not load this appeal: {error}</OpsNotice>;
  if (!d) return null;
  const a = d.appeal;
  const open = a.status === "pending" || a.status === "escalated";
  const decide = async (outcome: Schemas["AppealDecision"]["outcome"]) => {
    if (!note.trim()) {
      setFormError("Add a reviewer note first.");
      return;
    }
    setBusy(true);
    setFormError(null);
    try {
      const next = unwrap(
        await api.POST("/moderation/appeals/{appeal_id}/decision", {
          params: { path: { appeal_id: id }, header: { "Idempotency-Key": idempotencyKey() } },
          body: { outcome, note: note.trim() },
        }),
      );
      setD({ ...d, appeal: next });
      if (next.target_type === "video" && video) setVideo({ ...video, video: { ...video.video, state: next.status === "overturned" ? "published" : video.video.state } });
      onDecided();
    } catch (err) {
      setFormError((err as Error).message);
    } finally {
      setBusy(false);
    }
  };
  const handle = user ? `@${user.user.handle}` : shortId("U", a.appellant_id);
  return (
    <>
      <section className="op-card op-card-pad ad-acase" data-media={a.target_type === "video" ? undefined : "none"} aria-labelledby="ap-h">
        {a.target_type === "video" ? (
          <div className="ad-player">
            {video?.video.playback ? <Player playback={video.video.playback} label="Appealed video" /> : <p className="ad-player-empty">{video ? "No playable rendition." : "Loading video…"}</p>}
          </div>
        ) : null}
        <div className="ad-acase-body">
          <div className="op-row" style={{ justifyContent: "space-between", alignItems: "flex-start", flexWrap: "wrap" }}>
            <h2 id="ap-h" className="op-h2" style={{ margin: 0 }}>
              <OpsLink to={`/users/${a.appellant_id}`}>{handle}</OpsLink>
              {video ? ` · “${video.video.caption || "Untitled video"}”` : ""}
            </h2>
            <span className="op-pill" data-tone={STATUS_TONE[a.status]}>
              {STATUS_TEXT[a.status]} · {age(a.created_at)}
            </span>
          </div>
          <p className="op-mono op-mu" style={{ margin: 0 }}>
            {shortId("APL", a.id)} · {a.target_type === "video" ? shortId("V", a.target_id) : "account"} · filed {when(a.created_at)}
          </p>
          <div className="op-grid ad-two">
            <div className="ad-box">
              <span className="op-mu">Original action</span>
              <strong>{ACTION_TEXT[a.original_action]}</strong>
            </div>
            <div className="ad-box">
              <span className="op-mu">Policy</span>
              <strong>{a.original_reason}</strong>
            </div>
          </div>
          <div>
            <span className="op-mu">Creator’s appeal</span>
            <blockquote className="ad-box ad-quote">“{a.statement}”</blockquote>
          </div>
          <p className="op-mu" style={{ margin: 0 }}>
            Account: {standingText(d.standing)} · Strikes (90 days): {d.strikes} · Previous appeals: {d.previous_appeals}
            {user ? ` · Followers: ${user.followers.toLocaleString()}` : ""}
          </p>
          {a.decided_at || a.decision_note ? (
            <p style={{ margin: 0 }}>
              <strong>Decision note:</strong> {a.decision_note}
              {a.decided_at ? <span className="op-mu"> · {when(a.decided_at)}</span> : null}
            </p>
          ) : null}
        </div>
      </section>
      {open ? (
        <section className="op-card op-card-pad" aria-labelledby="sr-h">
          <h2 id="sr-h" className="op-h2">
            Second review
          </h2>
          <label className="op-field">
            Reviewer note
            <small>Required. The creator sees it with the outcome, and it is in the audit log.</small>
            <textarea className="op-input ad-note" value={note} maxLength={500} onChange={(e) => setNote(e.target.value)} />
          </label>
          {formError ? (
            <p className="op-err" role="alert">
              {formError}
            </p>
          ) : null}
          <div className="op-row ad-adecide">
            <button type="button" className="op-btn" data-variant="ink" disabled={busy} onClick={() => void decide("overturn")}>
              {a.target_type === "video" ? "Overturn · restore video" : "Overturn · reinstate account"}
            </button>
            <button type="button" className="op-btn" disabled={busy} onClick={() => void decide("uphold")}>
              Uphold decision
            </button>
            {a.status === "pending" ? (
              <button type="button" className="op-btn" disabled={busy} onClick={() => void decide("escalate")}>
                Escalate to policy team
              </button>
            ) : null}
          </div>
        </section>
      ) : null}
    </>
  );
}
