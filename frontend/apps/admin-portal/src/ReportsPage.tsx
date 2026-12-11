import { unwrap, type Schemas } from "@loop/api-client";
import { Icon, onTabListKeyDown } from "@loop/ui";
import { age, navigate, OpsLink, OpsNotice, useLocation } from "@loop/ui/ops";
import { useCallback, useEffect, useState } from "react";
import { useApi } from "./api";
import { minutes, policy, shortId, STATUS_LABEL, TARGET_LABEL, type ModReport } from "./format";
import { AdminShell } from "./Shell";

// Admin 02 Abuse reports: KPIs and the review queue, oldest first, with
// status tabs. "Review next" opens the oldest open report. Risk scores,
// assignees and regions in the design wait for an ML scorer and case
// assignment (not in scope yet); the columns shown are what the API holds.
const TABS: ModReport["status"][] = ["open", "action_taken", "no_violation"];

export function ReportsPage() {
  const api = useApi();
  const { query } = useLocation();
  const status = (TABS.find((t) => t === query.get("status")) ?? "open") as ModReport["status"];
  const [items, setItems] = useState<ModReport[]>([]);
  const [cursor, setCursor] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [stats, setStats] = useState<Schemas["ModerationStats"] | null>(null);

  const load = useCallback(
    async (from?: string) => {
      setLoading(true);
      setError(null);
      try {
        const page = unwrap(
          await api.GET("/moderation/reports", {
            params: {
              query: { status, limit: 50, ...(from ? { cursor: from } : {}) },
            },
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
    [api, status],
  );
  useEffect(() => {
    void load();
  }, [load]);
  useEffect(() => {
    void api.GET("/moderation/stats").then((r) => r.data && setStats(r.data));
  }, [api]);

  const next = items.find((r) => r.status === "open");
  return (
    <AdminShell
      crumb="Trust & Safety"
      title="Abuse reports"
      actions={
        <button
          type="button"
          className="op-btn"
          data-variant="ink"
          disabled={status !== "open" || !next}
          onClick={() => next && navigate(`/reports/${next.id}`)}
        >
          <Icon name="bolt" size={16} />
          Review next
        </button>
      }
    >
      {stats ? (
        <div className="op-grid ad-kpis4">
          <div className="op-card op-kpi">
            <span className="kl">Open reports</span>
            <span className="kv">{stats.open.toLocaleString()}</span>
          </div>
          <div className="op-card op-kpi">
            <span className="kl">Breaching SLA</span>
            <span className="kv" data-bad={stats.breaching_sla > 0 || undefined}>
              {stats.breaching_sla.toLocaleString()}
            </span>
            <span className="op-mu" style={{ fontSize: 12.5 }}>
              Target: actioned within {minutes(stats.sla_minutes)}
            </span>
          </div>
          <div className="op-card op-kpi">
            <span className="kl">Median time to action</span>
            <span className="kv">{minutes(stats.median_minutes_to_decision_24h)}</span>
          </div>
          <div className="op-card op-kpi">
            <span className="kl">Decided in 24h</span>
            <span className="kv">{stats.decided_24h.toLocaleString()}</span>
          </div>
        </div>
      ) : null}
      <div className="op-row" role="tablist" onKeyDown={onTabListKeyDown} aria-label="Report status">
        {TABS.map((t) => (
          <OpsLink key={t} to={t === "open" ? "/reports" : `/reports?status=${t}`} role="tab" aria-selected={t === status} tabIndex={t === status ? 0 : -1} className="ad-tab">
            {STATUS_LABEL[t]}
          </OpsLink>
        ))}
      </div>
      {error ? <OpsNotice>Could not load reports: {error}</OpsNotice> : null}
      <section className="op-card" aria-label={`${STATUS_LABEL[status]} reports`}>
        <div className="ad-scroll" tabIndex={0} role="group" aria-label="Table, scrolls sideways on small screens">
          <table className="op-table">
            <thead>
              <tr>
                <th scope="col">ID</th>
                <th scope="col">Reported content</th>
                <th scope="col">Policy</th>
                <th scope="col">Age</th>
                <th scope="col">Status</th>
              </tr>
            </thead>
            <tbody>
              {items.map((r) => (
                <tr key={r.id} className="ad-rowlink">
                  <td className="op-mono">
                    <OpsLink to={`/reports/${r.id}`}>{shortId("R", r.id)}</OpsLink>
                  </td>
                  <td>
                    <strong>{TARGET_LABEL[r.target_type]}</strong>{" "}
                    <span className="op-mono op-mu">{shortId(r.target_type[0]!.toUpperCase(), r.target_id)}</span>
                    {r.details ? <div className="op-mu ad-clip">{r.details}</div> : null}
                  </td>
                  <td>{policy(r)}</td>
                  <td className="op-mono">{age(r.created_at)}</td>
                  <td>
                    <span className="op-pill" data-tone={r.status === "open" ? "warn" : "ok"}>
                      {STATUS_LABEL[r.status]}
                    </span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {!loading && items.length === 0 && !error ? <p className="op-empty">No {STATUS_LABEL[status].toLowerCase()} reports.</p> : null}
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
