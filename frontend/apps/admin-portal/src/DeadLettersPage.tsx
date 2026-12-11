import { unwrap, type Schemas } from "@loop/api-client";
import { OpsNotice } from "@loop/ui/ops";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { useApi } from "./api";
import { when } from "./format";
import { AdminShell } from "./Shell";

// Dead letters (ADR 0027): events a consumer gave up on after 20 tries.
// An administrator reads the error, fixes the cause, then replays the
// event to that consumer alone, or dismisses it. Both are audited.
type DeadLetter = Schemas["DeadLetter"];
type Status = DeadLetter["status"];

export const CONSUMERS = ["", "notifications", "search-indexer", "analytics", "content-media", "media-worker"];
const STATUS_LABEL: Record<Status, string> = { open: "Open", replayed: "Replayed", dismissed: "Dismissed" };
const STATUS_TONE: Record<Status, string> = { open: "bad", replayed: "ok", dismissed: "warn" };

export function DeadLettersPage() {
  const api = useApi();
  const [status, setStatus] = useState<Status>("open");
  const [consumer, setConsumer] = useState("");
  const [applied, setApplied] = useState<{ status: Status; consumer: string }>({ status: "open", consumer: "" });
  const [items, setItems] = useState<DeadLetter[]>([]);
  const [cursor, setCursor] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [result, setResult] = useState("");

  const load = useCallback(
    async (from?: string) => {
      setLoading(true);
      setError(null);
      try {
        const query = {
          limit: 50,
          status: applied.status,
          ...(applied.consumer ? { consumer: applied.consumer } : {}),
          ...(from ? { cursor: from } : {}),
        };
        const page = unwrap(await api.GET("/admin/dead-letters", { params: { query } }));
        setItems((prev) => (from ? [...prev, ...page.items] : page.items));
        setCursor(page.next_cursor);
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

  const apply = (e: FormEvent) => {
    e.preventDefault();
    setResult("");
    setApplied({ status, consumer });
  };

  const act = async (d: DeadLetter, what: "replay" | "dismissal") => {
    setBusy(d.id);
    setError(null);
    try {
      const params = { path: { dead_letter_id: d.id } };
      const done = unwrap(
        what === "replay"
          ? await api.POST("/admin/dead-letters/{dead_letter_id}/replay", { params })
          : await api.POST("/admin/dead-letters/{dead_letter_id}/dismissal", { params }),
      );
      // The row leaves an "open" list; other lists show its new state.
      setItems((prev) => (applied.status === "open" ? prev.filter((x) => x.id !== d.id) : prev.map((x) => (x.id === d.id ? done : x))));
      setResult(
        what === "replay"
          ? `Replayed ${d.subject} to ${d.consumer}. If it fails again it comes back here.`
          : `Dismissed ${d.subject} for ${d.consumer}.`,
      );
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(null);
    }
  };

  return (
    <AdminShell crumb="Platform" title="Dead letters">
      <form className="op-card op-card-pad ad-filters" onSubmit={apply} aria-label="Filter dead letters">
        <label className="op-field">
          Status
          <select className="op-input" value={status} onChange={(e) => setStatus(e.target.value as Status)}>
            {(Object.keys(STATUS_LABEL) as Status[]).map((s) => (
              <option key={s} value={s}>
                {STATUS_LABEL[s]}
              </option>
            ))}
          </select>
        </label>
        <label className="op-field">
          Consumer
          <select className="op-input" value={consumer} onChange={(e) => setConsumer(e.target.value)}>
            {CONSUMERS.map((c) => (
              <option key={c} value={c}>
                {c || "All consumers"}
              </option>
            ))}
          </select>
        </label>
        <button type="submit" className="op-btn" data-variant="ink">
          Apply
        </button>
      </form>
      <p className="op-mu ad-dlhelp">
        A consumer gives up on an event after 20 tries. Fix the cause first (the error and the Logs screen help), then replay: the event goes
        to that consumer only, and an event that already took effect changes nothing.
      </p>
      {error ? <OpsNotice>Could not complete the request: {error}</OpsNotice> : null}
      <p role="status" className="ad-dlresult">
        {result}
      </p>
      <section className="op-card" aria-label="Dead letters">
        <div className="ad-scroll" tabIndex={0} role="group" aria-label="Table, scrolls sideways on small screens">
          <table className="op-table">
            <thead>
              <tr>
                <th scope="col">Last failed</th>
                <th scope="col">Consumer</th>
                <th scope="col">Event</th>
                <th scope="col">Error</th>
                <th scope="col">Tries</th>
                <th scope="col">Status</th>
                <th scope="col">
                  <span className="ad-sr">Actions</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {items.map((d) => (
                <tr key={d.id}>
                  <td className="op-mono">{when(d.last_failed_at)}</td>
                  <td className="op-mono">{d.consumer}</td>
                  <td>
                    <details className="ad-dlevent">
                      <summary>
                        <span className="op-mono">{d.subject}</span>
                      </summary>
                      <dl className="ad-dlmeta">
                        <dt>Event ID</dt>
                        <dd className="op-mono">{d.event_id}</dd>
                        <dt>First failed</dt>
                        <dd className="op-mono">{when(d.first_failed_at)}</dd>
                      </dl>
                      <pre className="ad-dlpayload" tabIndex={0} aria-label="Event body">
                        {d.payload}
                        {d.payload_truncated ? "\n…" : ""}
                      </pre>
                    </details>
                  </td>
                  <td className="op-mono ad-clip" title={d.error}>
                    {d.error}
                  </td>
                  <td className="op-num">
                    {d.deliveries}
                    {d.failures > 1 ? <span className="op-mu"> ×{d.failures}</span> : null}
                  </td>
                  <td>
                    <span className="op-pill" data-tone={STATUS_TONE[d.status]}>
                      {STATUS_LABEL[d.status]}
                    </span>
                  </td>
                  <td>
                    {d.status === "open" ? (
                      <div className="op-row ad-dlacts">
                        <button
                          type="button"
                          className="op-btn"
                          data-variant="ink"
                          disabled={busy === d.id}
                          aria-label={`Replay ${d.subject} to ${d.consumer}`}
                          onClick={() => void act(d, "replay")}
                        >
                          Replay
                        </button>
                        <button
                          type="button"
                          className="op-btn"
                          disabled={busy === d.id}
                          aria-label={`Dismiss ${d.subject} for ${d.consumer}`}
                          onClick={() => void act(d, "dismissal")}
                        >
                          Dismiss
                        </button>
                      </div>
                    ) : null}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {!loading && items.length === 0 && !error ? (
          <p className="op-empty">{applied.status === "open" ? "No dead letters. Every consumer is keeping up." : "None match."}</p>
        ) : null}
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
