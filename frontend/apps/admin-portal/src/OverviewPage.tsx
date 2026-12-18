import { unwrap, type Schemas } from "@loop/api-client";
import { OpsLink, OpsNotice } from "@loop/ui/ops";
import { useCallback, useEffect, useState } from "react";
import { useApi } from "./api";
import { minutes } from "./format";
import { AdminShell } from "./Shell";

// Admin 01 Overview (Trust & Safety monitor): queue KPIs, reports received
// vs. actioned per hour, and the open queue by policy. Refreshes every 30 s
// as in the design. Incidents (alerts firing in Prometheus) and system
// health come from /admin/health (ADR 0043).
type Stats = Schemas["ModerationStats"];
type Health = Schemas["SystemHealth"];

export function OverviewPage() {
  const api = useApi();
  const [stats, setStats] = useState<Stats | null>(null);
  const [at, setAt] = useState<Date | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [health, setHealth] = useState<Health | null>(null);
  const [healthError, setHealthError] = useState<string | null>(null);
  const load = useCallback(async () => {
    const [s, h] = await Promise.allSettled([api.GET("/moderation/stats").then(unwrap), api.GET("/admin/health").then(unwrap)]);
    if (s.status === "fulfilled") {
      setStats(s.value);
      setAt(new Date());
      setError(null);
    } else setError((s.reason as Error).message);
    if (h.status === "fulfilled") {
      setHealth(h.value);
      setHealthError(null);
    } else setHealthError((h.reason as Error).message);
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
      <SystemHealth health={health} error={healthError} />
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

const STATUS_LABEL: Record<Schemas["HealthComponent"]["status"], string> = { up: "Up", degraded: "Degraded", down: "Down" };
const TONE: Record<Schemas["HealthComponent"]["status"], string | undefined> = { up: "ok", degraded: "warn", down: "bad" };

function SystemHealth({ health, error }: { health: Health | null; error: string | null }) {
  const down = health?.components.filter((c) => c.status !== "up").length ?? 0;
  return (
    <div className="op-grid ad-split">
      <section className="op-card op-card-pad" aria-labelledby="incidents-h">
        <div className="op-row">
          <h2 id="incidents-h" className="op-h2">
            Incidents
          </h2>
          <div className="op-grow" />
          {health ? <span className="op-pill" data-tone={health.incidents.some((i) => i.state === "firing") ? "bad" : "ok"}>{health.incidents.length ? `${health.incidents.length} open` : "All clear"}</span> : null}
        </div>
        {error ? <OpsNotice>Could not load system health: {error}</OpsNotice> : null}
        {health && !health.monitoring ? <p className="op-mu">Monitoring (Prometheus) did not answer, so alerts are not shown. The checks on the right still run.</p> : null}
        {health && health.monitoring && health.incidents.length === 0 ? <p className="op-mu">No alerts are firing.</p> : null}
        {health?.incidents.length ? (
          <ul className="ad-incidents">
            {health.incidents.map((i) => (
              <li key={i.name + i.since}>
                <div className="op-row">
                  <span className="op-pill" data-tone={i.state === "firing" ? "bad" : "warn"}>
                    {i.state === "firing" ? "Firing" : "Pending"}
                  </span>
                  <strong className="op-grow">{i.name}</strong>
                  <span className="op-mono op-mu">{i.severity}</span>
                </div>
                <p className="op-mu">
                  {i.summary || "No summary."} Since {new Date(i.since).toLocaleString()}.
                  {i.runbook ? <> Runbook: <span className="op-mono">{i.runbook}</span></> : null}
                </p>
              </li>
            ))}
          </ul>
        ) : null}
      </section>
      <section className="op-card op-card-pad" aria-labelledby="health-h">
        <div className="op-row">
          <h2 id="health-h" className="op-h2">
            System health
          </h2>
          <div className="op-grow" />
          {health ? <span className="op-mu" style={{ fontSize: 12.5 }}>{down ? `${down} need attention` : "Everything up"} · checked {new Date(health.checked_at).toLocaleTimeString()}</span> : null}
        </div>
        {health ? (
          <table className="op-table ad-health">
            <caption className="ad-sr">Platform components</caption>
            <thead>
              <tr>
                <th scope="col">Component</th>
                <th scope="col">Status</th>
                <th scope="col">Detail</th>
                <th scope="col" className="op-num">ms</th>
              </tr>
            </thead>
            <tbody>
              {health.components.map((c) => (
                <tr key={c.name}>
                  <td>{c.name}</td>
                  <td>
                    <span className="op-pill" data-tone={TONE[c.status]}>
                      {STATUS_LABEL[c.status]}
                    </span>
                  </td>
                  <td className="op-mu">{c.detail}</td>
                  <td className="op-num op-mono">{c.latency_ms}</td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : !error ? (
          <p className="op-mu">Checking…</p>
        ) : null}
      </section>
    </div>
  );
}
