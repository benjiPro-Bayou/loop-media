import { unwrap, type Schemas } from "@loop/api-client";
import { OpsNotice } from "@loop/ui/ops";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { useApi } from "./api";
import { formatMoney } from "./money";
import { FinanceShell } from "./Shell";

// F4 Payee accounts, from the ledger: available balance, payouts waiting
// for a checker, and the last payout, per payee and currency. KYC, tax
// forms, holds and payout methods need services that do not exist yet
// (ADR 0018).
type Row = Schemas["PayeeBalance"];
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export function PayeesPage() {
  const api = useApi();
  const [rows, setRows] = useState<Row[] | null>(null);
  const [next, setNext] = useState<string | null>(null);
  const [filter, setFilter] = useState("");
  const [applied, setApplied] = useState<string | undefined>();
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(
    async (cursor?: string) => {
      try {
        const page = unwrap(await api.GET("/finance/payees", { params: { query: { limit: 50, payee_id: applied, cursor } } }));
        setRows((cur) => (cursor ? [...(cur ?? []), ...page.items] : page.items));
        setNext(page.next_cursor);
        setError(null);
      } catch (e) {
        setError((e as Error).message);
      }
    },
    [api, applied],
  );
  useEffect(() => {
    void load();
  }, [load]);

  function search(e: FormEvent) {
    e.preventDefault();
    const v = filter.trim();
    setApplied(UUID.test(v) ? v : undefined);
  }

  return (
    <FinanceShell crumb="Finance" title="Payee accounts">
      <form className="op-row fi-filter" onSubmit={search} role="search">
        <label className="op-field">
          Payee user ID
          <input className="op-input op-mono" value={filter} onChange={(e) => setFilter(e.target.value)} placeholder="0b9a2c6e-3c55-4f1c-9a43-2f0f3b6d9a10" />
        </label>
        <button type="submit" className="op-btn">
          Find
        </button>
        {applied ? (
          <button
            type="button"
            className="op-btn"
            onClick={() => {
              setFilter("");
              setApplied(undefined);
            }}
          >
            Show all
          </button>
        ) : null}
      </form>
      {error ? <OpsNotice>Could not load payees: {error}</OpsNotice> : null}
      <section className="op-card" aria-labelledby="payees-h">
        <div className="op-row" style={{ padding: "12px 16px" }}>
          <h2 id="payees-h" className="op-h2">
            Payees
          </h2>
        </div>
        <div className="fi-scroll" tabIndex={0} role="region" aria-label="Payees table">
          <table className="op-table">
            <thead>
              <tr>
                <th>Payee</th>
                <th style={{ textAlign: "right" }}>Available</th>
                <th style={{ textAlign: "right" }}>Waiting for approval</th>
                <th>Last payout</th>
                <th>Account opened</th>
              </tr>
            </thead>
            <tbody>
              {rows?.map((r) => (
                <tr key={`${r.payee_id}-${r.currency}`}>
                  <td className="op-mono fi-id">{r.payee_id}</td>
                  <td className="op-num" style={{ fontWeight: 600 }}>
                    {formatMoney(r.available, r.currency)}
                  </td>
                  <td className="op-num">{r.pending_approval ? formatMoney(r.pending_approval, r.currency) : "—"}</td>
                  <td>{r.last_payout_at ? new Date(r.last_payout_at).toLocaleDateString() : "Never"}</td>
                  <td>{new Date(r.opened_at).toLocaleDateString()}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {rows && !rows.length ? <div className="op-empty">No payee accounts{applied ? " for this user" : ""}.</div> : null}
        {next ? (
          <div style={{ padding: 12 }}>
            <button type="button" className="op-btn" onClick={() => void load(next)}>
              Load more
            </button>
          </div>
        ) : null}
      </section>
    </FinanceShell>
  );
}
