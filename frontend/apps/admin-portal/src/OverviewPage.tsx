import { unwrap, type Schemas } from "@loop/api-client";
import { OpsLink, OpsNotice } from "@loop/ui/ops";
import { useCallback, useEffect, useState } from "react";
import { useApi } from "./api";
import { minutes } from "./format";
import { AdminShell } from "./Shell";

// Admin 01 Overview (Trust & Safety monitor): queue KPIs, reports received
// vs. actioned per hour, and the open queue by policy. Refreshes every 30 s
// as in the design. Incidents and system health have no API yet; they live
// in Prometheus and Alertmanager (ADR 0011).
type Stats = Schemas["ModerationStats"];

export function OverviewPage() {
  const api = useApi();
  const [stats, setStats] = useState<Stats | null>(null);
  const [at, setAt] = useState<Date | null>(null);
  const [error, setError] = useState<string | null>(null);
  const load = useCallback(async () => {
    try {
      setStats(unwrap(await api.GET("/moderation/stats")));
      setAt(new Date());
      setError(null);
    } catch (e) {
      setError((e as Error).message);
    }
  }, [api]);
  useEffect(() => {
    void load();
    const t = setInterval(() => void load(), 30_000);
    return () => clearInterval(t);
  }, [load]);

  return (
    <AdminShell crumb="Monitor" title="Overview">
      <div className="op-row">
        <span className="op-pill">Last 24 hours</span>
        <div className="op-grow" />
        <span className="op-mu" style={{ fontSize: 12.5 }} aria-live="polite">
          {at ? `Updated ${at.toLocaleTimeString()} · auto-refresh 30s` : "Loading…"}
        </span>
      </div>
      {error ? <OpsNotice>Could not load the overview: {error}</OpsNotice> : null}
      {stats ? (
        <>
          <div className="op-grid ad-kpis4">
            <Kpi label="Open reports" value={stats.open.toLocaleString()} detail={<OpsLink to="/reports">Open the queue</OpsLink>} />
            <Kpi
              label="Breaching SLA"
              value={stats.breaching_sla.toLocaleString()}
              bad={stats.breaching_sla > 0}
              detail={`Target: actioned within ${minutes(stats.sla_minutes)}`}
            />
            <Kpi
              label="Median time to action"
              value={minutes(stats.median_minutes_to_decision_24h)}
              detail={`${stats.decided_24h.toLocaleString()} decided in 24h`}
            />
            <Kpi label="Reports received" value={stats.received_24h.toLocaleString()} detail="In the last 24 hours" />
          </div>
          <div className="op-grid ad-split">
            <section className="op-card op-card-pad" aria-labelledby="hourly-h">
              <div className="op-row">
                <h2 id="hourly-h" className="op-h2">
                  Reports received vs. actioned · hourly
                </h2>
                <div className="op-grow" />
                <span className="ad-key" data-k="recv">
                  Received
                </span>
                <span className="ad-key" data-k="dec">
                  Actioned
                </span>
              </div>
              <HourlyChart hourly={stats.hourly} />
            </section>
            <section className="op-card op-card-pad" aria-labelledby="policy-h">
              <h2 id="policy-h" className="op-h2">
                Open queue by policy
              </h2>
              {stats.open_by_reason.length === 0 ? <p className="op-mu">The queue is empty.</p> : null}
              <ul className="ad-bars">
                {stats.open_by_reason.map((r) => (
                  <li key={r.reason}>
                    <div className="op-row">
                      <span className="op-grow">{r.reason}</span>
                      <span className="op-num">{r.count.toLocaleString()}</span>
                    </div>
                    <div className="ad-bar" aria-hidden>
                      <i
                        style={{
                          width: `${(100 * r.count) / Math.max(1, stats.open)}%`,
                        }}
                      />
                    </div>
                  </li>
                ))}
              </ul>
            </section>
          </div>
        </>
      ) : null}
    </AdminShell>
  );
}

function Kpi({ label, value, detail, bad }: { label: string; value: string; detail?: React.ReactNode; bad?: boolean }) {
  return (
    <div className="op-card op-kpi">
      <span className="kl">{label}</span>
      <span className="kv" data-bad={bad || undefined}>
        {value}
      </span>
      {detail ? (
        <span className="op-mu" style={{ fontSize: 12.5 }}>
          {detail}
        </span>
      ) : null}
    </div>
  );
}

function HourlyChart({ hourly }: { hourly: Stats["hourly"] }) {
  const max = Math.max(1, ...hourly.map((h) => Math.max(h.received, h.decided)));
  const label = (iso: string) =>
    new Date(iso).toLocaleTimeString(undefined, {
      hour: "2-digit",
      minute: "2-digit",
    });
  return (
    <figure className="ad-chart" aria-label="Reports received and actioned per hour, last 24 hours">
      <div className="ad-cols">
        {hourly.map((h) => (
          <div key={h.hour} className="ad-col" title={`${label(h.hour)}: ${h.received} received, ${h.decided} actioned`}>
            <i data-k="recv" style={{ height: `${(100 * h.received) / max}%` }} />
            <i data-k="dec" style={{ height: `${(100 * h.decided) / max}%` }} />
          </div>
        ))}
      </div>
      <div className="ad-axis op-mono op-mu">
        {hourly
          .filter((_, i) => i % 4 === 0 || i === hourly.length - 1)
          .map((h) => (
            <span key={h.hour}>{label(h.hour)}</span>
          ))}
      </div>
      <table className="ad-sr">
        <caption>Reports per hour</caption>
        <thead>
          <tr>
            <th>Hour</th>
            <th>Received</th>
            <th>Actioned</th>
          </tr>
        </thead>
        <tbody>
          {hourly.map((h) => (
            <tr key={h.hour}>
              <td>{label(h.hour)}</td>
              <td>{h.received}</td>
              <td>{h.decided}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </figure>
  );
}
