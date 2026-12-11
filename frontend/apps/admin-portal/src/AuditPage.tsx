import { unwrap, type Schemas } from "@loop/api-client";
import { OpsNotice } from "@loop/ui/ops";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { useApi } from "./api";
import { when } from "./format";
import { AdminShell } from "./Shell";

// Admin 12 Audit trail: privileged actions from the hash-chained audit log,
// newest first, filterable by action or subject ID. Each row shows the
// start of its chain hash; `core-api audit-verify` checks the whole chain.
type Event = Schemas["AuditEvent"];

const ACTIONS = [
  "",
  "report.decided",
  "video.removed",
  "video.restored",
  "account.restrict",
  "account.suspend",
  "account.ban",
  "account.reinstate",
  "account.strike",
  "appeal.overturned",
  "appeal.upheld",
  "role.granted",
  "role.requested",
  "role.request_rejected",
  "role.revoked",
  "rule.created",
  "rule.updated",
  "keyword_list.created",
  "keyword_list.updated",
  "domain.blocked",
  "domain.unblocked",
  "payout.requested",
  "payout.approved",
  "connector.created",
  "connector.version_created",
];

export function AuditPage() {
  const api = useApi();
  const [action, setAction] = useState("");
  const [subject, setSubject] = useState("");
  const [applied, setApplied] = useState<{ action: string; subject: string }>({
    action: "",
    subject: "",
  });
  const [items, setItems] = useState<Event[]>([]);
  const [cursor, setCursor] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(
    async (from?: string) => {
      setLoading(true);
      setError(null);
      try {
        const query = {
          limit: 50,
          ...(applied.action ? { action: applied.action } : {}),
          ...(applied.subject ? { subject_id: applied.subject } : {}),
          ...(from ? { cursor: from } : {}),
        };
        const page = unwrap(await api.GET("/admin/audit", { params: { query } }));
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

  const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
  const subjectBad = subject.trim() !== "" && !uuid.test(subject.trim());
  const apply = (e: FormEvent) => {
    e.preventDefault();
    if (!subjectBad) setApplied({ action, subject: subject.trim() });
  };

  return (
    <AdminShell crumb="Platform" title="Audit trail">
      <form className="op-card op-card-pad ad-filters" onSubmit={apply} aria-label="Filter the audit trail">
        <label className="op-field">
          Action
          <select className="op-input" value={action} onChange={(e) => setAction(e.target.value)}>
            {ACTIONS.map((a) => (
              <option key={a} value={a}>
                {a || "All actions"}
              </option>
            ))}
          </select>
        </label>
        <label className="op-field">
          Subject ID
          <input
            className="op-input op-mono"
            value={subject}
            onChange={(e) => setSubject(e.target.value)}
            placeholder="Report, payout or connector UUID"
            aria-invalid={subjectBad || undefined}
            aria-describedby={subjectBad ? "subject-err" : undefined}
          />
          {subjectBad ? (
            <span id="subject-err" className="op-err">
              Enter a full UUID.
            </span>
          ) : null}
        </label>
        <button type="submit" className="op-btn" data-variant="ink">
          Apply
        </button>
      </form>
      {error ? <OpsNotice>Could not load the audit trail: {error}</OpsNotice> : null}
      <section className="op-card" aria-label="Audit events">
        <div className="ad-scroll" tabIndex={0} role="group" aria-label="Table, scrolls sideways on small screens">
          <table className="op-table">
            <thead>
              <tr>
                <th scope="col">#</th>
                <th scope="col">When</th>
                <th scope="col">Action</th>
                <th scope="col">Actor</th>
                <th scope="col">Subject</th>
                <th scope="col">Details</th>
                <th scope="col">Hash</th>
              </tr>
            </thead>
            <tbody>
              {items.map((e) => (
                <tr key={e.id}>
                  <td className="op-num">{e.seq}</td>
                  <td className="op-mono">{when(e.occurred_at)}</td>
                  <td>
                    <span className="op-pill">{e.action}</span>
                  </td>
                  <td className="op-mono">{e.actor_id ? e.actor_id.slice(0, 8) : "system"}</td>
                  <td className="op-mono">
                    {e.subject_type} {e.subject_id.slice(0, 8)}
                  </td>
                  <td className="op-mono ad-clip" title={JSON.stringify(e.details)}>
                    {Object.entries(e.details)
                      .map(([k, v]) => `${k}=${typeof v === "string" ? v : JSON.stringify(v)}`)
                      .join(" ")}
                  </td>
                  <td className="op-mono op-mu" title={e.hash}>
                    {e.hash.slice(0, 10)}…
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {!loading && items.length === 0 && !error ? <p className="op-empty">No audit events match.</p> : null}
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
