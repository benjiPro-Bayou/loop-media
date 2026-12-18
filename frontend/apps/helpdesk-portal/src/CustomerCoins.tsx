import { unwrap, type Schemas } from "@loop/api-client";
import { useState } from "react";
import { useApi } from "./api";
import { day, money } from "./format";

// The customer's coins for the customer panel (design O1): balance, latest
// purchases and wallet history, read-only. core-api records every look in
// the audit log, so the agent opens it on purpose.
type Coins = Schemas["CustomerCoins"];

const KIND: Record<Schemas["CoinTransaction"]["kind"], string> = {
  purchase: "Bought",
  gift_sent: "Gift sent",
  refund: "Refund",
  chargeback: "Chargeback",
  gift_reversed: "Gift reversed",
  adjustment: "Adjustment",
};
const STATUS: Record<Schemas["CoinPurchase"]["status"], string> = {
  pending: "pending",
  completed: "paid",
  failed: "failed",
  refunded: "refunded",
  charged_back: "charged back",
};

export function CustomerCoins({ userId }: { userId: string }) {
  const api = useApi();
  const [coins, setCoins] = useState<Coins | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  async function load() {
    setBusy(true);
    setError(null);
    try {
      setCoins(unwrap(await api.GET("/helpdesk/requesters/{user_id}/coins", { params: { path: { user_id: userId } } })));
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <section aria-label="Coins">
      <h3 className="hd-h3">Coins</h3>
      {!coins ? (
        <>
          <p className="op-mu hd-small">Balance, purchases and gifts. Opening them is recorded in the audit log.</p>
          <button type="button" className="op-btn" disabled={busy} onClick={() => void load()}>
            {busy ? "Loading…" : "Show coins"}
          </button>
          {error ? <p className="op-mu hd-small" role="alert">Could not load coins: {error}</p> : null}
        </>
      ) : (
        <>
          <dl className="hd-facts">
            <div>
              <dt>Balance</dt>
              <dd className="op-mono">{coins.coins.toLocaleString()}</dd>
            </div>
            <div>
              <dt>Purchases</dt>
              <dd className="op-mono">{coins.purchases.filter((p) => p.status === "completed").length}</dd>
            </div>
          </dl>
          {coins.purchases.length ? (
            <>
              <h4 className="hd-h4">Purchases</h4>
              <ul className="hd-history">
                {coins.purchases.slice(0, 5).map((p) => (
                  <li key={p.id}>
                    <span className="op-mono">{p.coins.toLocaleString()}</span> coins · {money(p.price.minor_units, p.price.currency)} ·{" "}
                    <span className="op-mu">
                      {STATUS[p.status]} · {day(p.created_at)}
                    </span>
                    {p.failure_reason ? <span className="op-mu"> · {p.failure_reason}</span> : null}
                  </li>
                ))}
              </ul>
            </>
          ) : null}
          <h4 className="hd-h4">Wallet history</h4>
          {coins.transactions.length ? (
            <ul className="hd-history">
              {coins.transactions.slice(0, 8).map((t) => (
                <li key={t.id}>
                  {KIND[t.kind]} ·{" "}
                  <span className="op-mono" data-tone={t.coins < 0 ? "neg" : undefined}>
                    {t.coins > 0 ? "+" : ""}
                    {t.coins.toLocaleString()}
                  </span>{" "}
                  · <span className="op-mu">{day(t.created_at)}</span>
                </li>
              ))}
            </ul>
          ) : (
            <p className="op-mu hd-small">No coin activity.</p>
          )}
        </>
      )}
    </section>
  );
}
