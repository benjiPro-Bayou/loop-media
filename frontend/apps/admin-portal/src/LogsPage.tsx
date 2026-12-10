import { unwrap, type Schemas } from "@loop/api-client";
import { OpsNotice } from "@loop/ui/ops";
import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { useApi } from "./api";
import { AdminShell } from "./Shell";

// Admin 11 Logs (ADR 0025): service logs from Loki through core-api.
// Filters are structured (services, level, text, request id, time range);
// the server builds the query, so no raw LogQL leaves the browser. Live
// tail re-runs the search every 5 seconds. The design's region picker and
// saved queries wait on OQ-LG2 and OQ-LG3.
type Line = Schemas["LogLine"];
type Level = Line["level"];

const RANGES = [
  { key: "15m", label: "Last 15 minutes", ms: 15 * 60_000 },
  { key: "1h", label: "Last hour", ms: 60 * 60_000 },
  { key: "6h", label: "Last 6 hours", ms: 6 * 60 * 60_000 },
  { key: "24h", label: "Last 24 hours", ms: 24 * 60 * 60_000 },
];
const LEVELS: Level[] = ["error", "warn", "info", "debug"];
const TAIL_MS = 5000;

type Filter = { services: string[]; level: Level | ""; contains: string; excludes: string; trace: string; range: string };
const EMPTY: Filter = { services: [], level: "", contains: "", excludes: "", trace: "", range: "15m" };

const time = (iso: string) => {
  const d = new Date(iso);
  return `${d.toISOString().slice(0, 10)} ${d.toISOString().slice(11, 23)}`;
};

function pretty(raw: string) {
  try {
    return JSON.stringify(JSON.parse(raw), null, 2);
  } catch {
    return raw;
  }
}

export function LogsPage() {
  const api = useApi();
  const [draft, setDraft] = useState<Filter>(EMPTY);
  const [applied, setApplied] = useState<Filter>(EMPTY);
  const [services, setServices] = useState<string[]>([]);
  const [page, setPage] = useState<Schemas["LogPage"] | null>(null);
  const [items, setItems] = useState<Line[]>([]);
  const [open, setOpen] = useState<number | null>(null);
  const [tail, setTail] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const span = useRef<{ start: string; end: string } | null>(null);

  useEffect(() => {
    void api.GET("/admin/logs/services").then((r) => r.data && setServices(r.data.items));
  }, [api]);

  const load = useCallback(
    async (from?: string) => {
      setLoading(true);
      setError(null);
      try {
        if (!from) {
          const end = new Date();
          const ms = RANGES.find((r) => r.key === applied.range)?.ms ?? 15 * 60_000;
          span.current = { start: new Date(end.getTime() - ms).toISOString(), end: end.toISOString() };
        }
        const query = {
          limit: 100,
          ...span.current,
          ...(applied.services.length ? { service: applied.services } : {}),
          ...(applied.level ? { level: applied.level } : {}),
          ...(applied.contains ? { contains: applied.contains } : {}),
          ...(applied.excludes ? { excludes: applied.excludes } : {}),
          ...(applied.trace ? { trace_id: applied.trace } : {}),
          ...(from ? { cursor: from } : {}),
        };
        const p = unwrap(await api.GET("/admin/logs", { params: { query } }));
        setPage(p);
        setItems((prev) => (from ? [...prev, ...p.items] : p.items));
        if (!from) setOpen(null);
      } catch (e) {
        setError((e as Error).message);
      } finally {
        setLoading(false);
      }
    },
    [api, applied],
  );
  useEffect(() => {
    void load();
  }, [load]);
  useEffect(() => {
    if (!tail) return;
    const t = setInterval(() => void load(), TAIL_MS);
    return () => clearInterval(t);
  }, [tail, load]);

  const run = (e: FormEvent) => {
    e.preventDefault();
    setApplied({ ...draft, contains: draft.contains.trim(), excludes: draft.excludes.trim(), trace: draft.trace.trim() });
  };
  const max = Math.max(1, ...(page?.volume.map((b) => b.count) ?? [1]));
  const set = <K extends keyof Filter>(k: K, v: Filter[K]) => setDraft((d) => ({ ...d, [k]: v }));
  return (
    <AdminShell
      crumb="System"
      title="Logs"
      actions={
        <button type="button" className="op-btn" data-variant={tail ? "accent" : "ink"} aria-pressed={tail} onClick={() => setTail((t) => !t)}>
          <span className="ad-dot" aria-hidden="true" />
          {tail ? "Live tail on" : "Live tail"}
        </button>
      }
    >
      <form className="ad-logq" onSubmit={run} aria-label="Log search">
        <div className="op-row ad-logq-row">
          <label className="op-field ad-grow">
            Contains
            <input className="op-input op-mono" value={draft.contains} maxLength={200} onChange={(e) => set("contains", e.target.value)} placeholder="text in the line" />
          </label>
          <label className="op-field ad-grow">
            Leave out
            <input className="op-input op-mono" value={draft.excludes} maxLength={200} onChange={(e) => set("excludes", e.target.value)} placeholder="/healthz" />
          </label>
          <label className="op-field">
            Request ID
            <input className="op-input op-mono" value={draft.trace} maxLength={64} onChange={(e) => set("trace", e.target.value)} placeholder="req_…" />
          </label>
        </div>
        <div className="op-row ad-logq-row">
          <label className="op-field">
            Time range
            <select className="op-input" value={draft.range} onChange={(e) => set("range", e.target.value)}>
              {RANGES.map((r) => (
                <option key={r.key} value={r.key}>
                  {r.label}
                </option>
              ))}
            </select>
          </label>
          <label className="op-field">
            Level
            <select className="op-input" value={draft.level} onChange={(e) => set("level", e.target.value as Level | "")}>
              <option value="">All levels</option>
              {LEVELS.map((l) => (
                <option key={l} value={l}>
                  {l}
                </option>
              ))}
            </select>
          </label>
          <fieldset className="op-field ad-fieldset ad-grow">
            <legend>Services {draft.services.length ? `(${draft.services.length})` : "(all)"}</legend>
            <div className="op-row ad-svcs">
              {services.map((s) => (
                <label key={s} className="ad-check">
                  <input
                    type="checkbox"
                    checked={draft.services.includes(s)}
                    onChange={(e) => set("services", e.target.checked ? [...draft.services, s] : draft.services.filter((x) => x !== s))}
                  />
                  {s}
                </label>
              ))}
              {services.length === 0 ? <span className="op-mu">No services have logged in the last 24 hours.</span> : null}
            </div>
          </fieldset>
          <button type="submit" className="op-btn" data-variant="ink">
            Run
          </button>
        </div>
      </form>
      {error ? <OpsNotice>Could not search logs: {error}</OpsNotice> : null}
      <p className="op-mono op-mu ad-logcount" role="status">
        {loading && !page ? "Searching…" : page ? `${items.length.toLocaleString()} of ${page.total.toLocaleString()} events` : ""}
      </p>
      <section className="op-card op-card-pad ad-volume" aria-label="Log volume">
        <svg className="ad-bars" viewBox="0 0 60 100" preserveAspectRatio="none" role="img" aria-label={`Matching log lines over time, ${page?.total ?? 0} in total`}>
          {span.current && page
            ? page.volume.map((b) => {
                const start = Date.parse(span.current!.start);
                const width = (Date.parse(span.current!.end) - start) / 60;
                const x = Math.min(59, Math.max(0, Math.floor((Date.parse(b.at) - start) / width)));
                const h = Math.max(2, (b.count / max) * 100);
                return <rect key={b.at} x={x + 0.1} width={0.8} y={100 - h} height={h} />;
              })
            : null}
        </svg>
        {span.current ? (
          <div className="op-row op-mono op-mu ad-axis">
            <span>{time(span.current.start).slice(11, 16)}</span>
            <span>{time(span.current.end).slice(11, 16)} UTC</span>
          </div>
        ) : null}
      </section>
      <section className="ad-logs" aria-label="Log lines">
        <div className="ad-scroll" tabIndex={0} role="group" aria-label="Table, scrolls sideways on small screens">
          <table className="ad-logtable">
            <thead>
              <tr>
                <th scope="col">Timestamp (UTC)</th>
                <th scope="col">Level</th>
                <th scope="col">Service</th>
                <th scope="col">Message</th>
                <th scope="col">Request</th>
              </tr>
            </thead>
            <tbody>
              {items.map((l, i) => (
                <LogRow key={`${l.at}-${i}`} line={l} open={open === i} toggle={() => setOpen(open === i ? null : i)} />
              ))}
            </tbody>
          </table>
        </div>
        {page && items.length === 0 ? <p className="ad-logempty">No log lines match.</p> : null}
        {page?.next_cursor ? (
          <button type="button" className="op-btn ad-older" onClick={() => void load(page.next_cursor!)} disabled={loading}>
            Load older
          </button>
        ) : null}
      </section>
    </AdminShell>
  );
}

function LogRow({ line, open, toggle }: { line: Line; open: boolean; toggle: () => void }) {
  return (
    <>
      <tr data-level={line.level}>
        <td className="ad-ts">{time(line.at)}</td>
        <td className="ad-lv">{line.level.toUpperCase()}</td>
        <td className="ad-svc">{line.service}</td>
        <td>
          <button type="button" className="ad-msg" aria-expanded={open} onClick={toggle}>
            {line.message}
          </button>
        </td>
        <td className="ad-tr">{line.trace_id}</td>
      </tr>
      {open ? (
        <tr className="ad-rawrow">
          <td colSpan={5}>
            <pre className="ad-raw">{pretty(line.raw)}</pre>
          </td>
        </tr>
      ) : null}
    </>
  );
}
