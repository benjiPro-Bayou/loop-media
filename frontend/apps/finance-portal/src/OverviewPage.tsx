import { unwrap, type Schemas } from "@loop/api-client";
import { OpsLink, OpsNotice } from "@loop/ui/ops";
import { useEffect, useState } from "react";
import { useApi } from "./api";
import { formatMoney } from "./money";
import { FinanceShell } from "./Shell";

// F1 Treasury overview, from the ledger: what the platform owes payees,
// payouts in transit, waiting for a checker, and approved in 30 days, per
// currency. Bank balances, money flow and the settlement calendar need bank
// connections and settlement runs, which do not exist yet (ADR 0018).
type Row = Schemas["CurrencyOverview"];

export function OverviewPage() {
  const api = useApi();
  const [rows, setRows] = useState<Row[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    api
      .GET("/finance/overview", {})
      .then((r) => setRows(unwrap(r).currencies))
      .catch((e: Error) => setError(e.message));
  }, [api]);
  const waiting = rows?.reduce((n, r) => n + r.pending_approval_count, 0) ?? 0;
  const sum = (f: (r: Row) => number) => (rows?.length ? rows.map((r) => formatMoney(f(r), r.currency)).join(" · ") : "—");
  return (
    <FinanceShell crumb="Finance" title="Treasury overview">
      {error ? <OpsNotice>Could not load the overview: {error}</OpsNotice> : null}
      <div className="op-grid op-kpis fi-kpis4">
        <div className="op-card op-kpi">
          <span className="kl">Owed to payees</span>
          <span className="kv fi-amt">{sum((r) => r.owed_to_payees)}</span>
          <span className="op-mono op-mu">{rows ? `${rows.reduce((n, r) => n + r.payees, 0).toLocaleString()} payee accounts` : ""}</span>
        </div>
        <div className="op-card op-kpi">
          <span className="kl">In transit</span>
          <span className="kv fi-amt">{sum((r) => r.in_transit)}</span>
          <span className="op-mono op-mu">requested, not yet settled</span>
        </div>
        <div className="op-card op-kpi" data-variant="ink">
          <span className="kl">Waiting for approval</span>
          <span className="kv">{waiting}</span>
          <OpsLink to="/payouts" className="op-mono">
            Review payouts
          </OpsLink>
        </div>
        <div className="op-card op-kpi">
          <span className="kl">Approved · 30 days</span>
          <span className="kv fi-amt">{sum((r) => r.approved_30d_amount)}</span>
          <span className="op-mono op-mu">{rows ? `${rows.reduce((n, r) => n + r.approved_30d_count, 0)} payouts` : ""}</span>
        </div>
      </div>
      <section className="op-card" aria-labelledby="cur-h">
        <div className="op-row" style={{ padding: "12px 16px" }}>
          <h2 id="cur-h" className="op-h2">
            By currency
          </h2>
        </div>
        <div className="fi-scroll" tabIndex={0} role="region" aria-label="By currency table">
          <table className="op-table">
            <thead>
              <tr>
                <th>Currency</th>
                <th style={{ textAlign: "right" }}>Owed to payees</th>
                <th style={{ textAlign: "right" }}>Payees</th>
                <th style={{ textAlign: "right" }}>In transit</th>
                <th style={{ textAlign: "right" }}>Waiting for approval</th>
                <th style={{ textAlign: "right" }}>Approved · 30 days</th>
              </tr>
            </thead>
            <tbody>
              {rows?.map((r) => (
                <tr key={r.currency}>
                  <td className="op-mono">{r.currency}</td>
                  <td className="op-num">{formatMoney(r.owed_to_payees, r.currency)}</td>
                  <td className="op-num">{r.payees.toLocaleString()}</td>
                  <td className="op-num">{formatMoney(r.in_transit, r.currency)}</td>
                  <td className="op-num">
                    {r.pending_approval_count} · {formatMoney(r.pending_approval_amount, r.currency)}
                  </td>
                  <td className="op-num">
                    {r.approved_30d_count} · {formatMoney(r.approved_30d_amount, r.currency)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {rows && !rows.length ? <div className="op-empty">No ledger activity yet.</div> : null}
      </section>
    </FinanceShell>
  );
}
