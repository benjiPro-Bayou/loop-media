import { unwrap, type Schemas } from "@loop/api-client";
import { OpsNotice } from "@loop/ui/ops";
import { useCallback, useEffect, useState } from "react";
import { useApi } from "./api";
import { formatMoney } from "./money";
import { FinanceShell } from "./Shell";

// Ledger journal (the ledger side of F3 Reconciliation): every balanced
// journal entry with its postings, newest first. Debits are positive,
// credits negative; each entry sums to zero. Matching against bank
// statements needs a statement feed from the bank connectors (ADR 0018).
type Entry = Schemas["JournalEntry"];

const KIND: Record<string, string> = { payout_requested: "Payout requested", dev_credit: "Credit (development)", test_credit: "Credit (test)" };
const ACCOUNT: Record<string, string> = { payee_liability: "Payee liability", payouts_in_transit: "Payouts in transit", gift_revenue: "Gift revenue" };

export function JournalPage() {
  const api = useApi();
  const [rows, setRows] = useState<Entry[] | null>(null);
  const [next, setNext] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const load = useCallback(
    async (cursor?: string) => {
      try {
        const page = unwrap(await api.GET("/finance/journal", { params: { query: { limit: 50, cursor } } }));
        setRows((cur) => (cursor ? [...(cur ?? []), ...page.items] : page.items));
        setNext(page.next_cursor);
      } catch (e) {
        setError((e as Error).message);
      }
    },
    [api],
  );
  useEffect(() => {
    void load();
  }, [load]);

  return (
    <FinanceShell crumb="Books" title="Ledger journal">
      {error ? <OpsNotice>Could not load the journal: {error}</OpsNotice> : null}
      <section className="op-card" aria-labelledby="j-h">
        <div className="op-row" style={{ padding: "12px 16px" }}>
          <h2 id="j-h" className="op-h2">
            Journal entries
          </h2>
          <span className="op-grow" />
          <span className="op-mu" style={{ fontSize: 12.5 }}>
            Append-only · debit +, credit −
          </span>
        </div>
        <div className="fi-scroll" tabIndex={0} role="region" aria-label="Journal table">
          <table className="op-table">
            <thead>
              <tr>
                <th>When</th>
                <th>Entry</th>
                <th>Account</th>
                <th style={{ textAlign: "right" }}>Amount</th>
              </tr>
            </thead>
            <tbody>
              {rows?.flatMap((e) =>
                e.postings.map((p, i) => (
                  <tr key={`${e.id}-${i}`} className={i === 0 ? "fi-first" : undefined}>
                    <td>{i === 0 ? new Date(e.created_at).toLocaleString() : ""}</td>
                    <td>
                      {i === 0 ? (
                        <>
                          <div>{KIND[e.kind] ?? e.kind}</div>
                          <div className="op-mono op-mu fi-id">{e.reference}</div>
                        </>
                      ) : null}
                    </td>
                    <td>
                      <div>{ACCOUNT[p.account_code] ?? p.account_code}</div>
                      {p.owner_id ? <div className="op-mono op-mu fi-id">{p.owner_id}</div> : null}
                    </td>
                    <td className="op-num" data-credit={p.amount_minor < 0 || undefined}>
                      {p.amount_minor < 0 ? "−" : "+"}
                      {formatMoney(Math.abs(p.amount_minor), p.currency)}
                    </td>
                  </tr>
                )),
              )}
            </tbody>
          </table>
        </div>
        {rows && !rows.length ? <div className="op-empty">No journal entries yet.</div> : null}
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
