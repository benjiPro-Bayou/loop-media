"use client";
import { idempotencyKey, unwrap, type Schemas } from "@loop/api-client";
import { formatCount, Icon, onTabListKeyDown, ProblemNotice, timeAgo } from "@loop/ui";
import { useCallback, useEffect, useState } from "react";
import { AppShell } from "@/components/AppShell";
import { useApi } from "@/lib/api";
import { money } from "@/lib/shop";

// Coins (phone screen F6 on the web, ADR 0034): balance, packs in birr or
// dollars, and the wallet history. Buying opens the payment provider's
// checkout in a new tab; Loop never sees card details. The coins arrive
// when the provider confirms, so the page polls the purchase.
const CURRENCIES = ["ETB", "USD"] as const;
const POLL_MS = 2000;
const WAIT_MS = 5 * 60_000;

const KIND: Record<Schemas["CoinTransaction"]["kind"], string> = {
  purchase: "Bought coins",
  gift_sent: "Sent a gift",
  refund: "Refund",
  chargeback: "Chargeback",
  gift_reversed: "Gift reversed",
  adjustment: "Adjustment",
};

export default function CoinsPage() {
  const { api } = useApi();
  const [currency, setCurrency] = useState<(typeof CURRENCIES)[number]>("ETB");
  const [balance, setBalance] = useState<number | null>(null);
  const [packs, setPacks] = useState<Schemas["CoinPack"][] | null>(null);
  const [history, setHistory] = useState<Schemas["CoinTransaction"][]>([]);
  const [buying, setBuying] = useState<string | null>(null);
  const [note, setNote] = useState<{ tone: "ok" | "bad"; text: string } | null>(null);

  const loadWallet = useCallback(() => {
    api
      .GET("/coins/wallet")
      .then((r) => setBalance(unwrap(r).coins))
      .catch(() => setBalance(null));
    api
      .GET("/coins/wallet/transactions", { params: { query: { limit: 30 } } })
      .then((r) => setHistory(unwrap(r).items))
      .catch(() => undefined);
  }, [api]);
  useEffect(loadWallet, [loadWallet]);
  useEffect(() => {
    setPacks(null);
    api
      .GET("/coins/packs", { params: { query: { currency } } })
      .then((r) => setPacks(unwrap(r).items.filter((p) => p.active).sort((a, b) => a.coins - b.coins)))
      .catch(() => setPacks([]));
  }, [api, currency]);

  async function buy(pack: Schemas["CoinPack"]) {
    setBuying(pack.id);
    setNote(null);
    // Open the tab inside the click so pop-up blockers allow it.
    const tab = window.open("about:blank", "_blank");
    try {
      const r = await api.POST("/coins/purchases", { params: { header: { "Idempotency-Key": idempotencyKey() } }, body: { pack_id: pack.id } });
      if (r.error) throw new Error(r.error.detail ?? r.error.title);
      const purchase = r.data;
      if (purchase.checkout_url) {
        if (tab) tab.location.href = purchase.checkout_url;
        else window.location.href = purchase.checkout_url;
      } else tab?.close();
      const until = Date.now() + WAIT_MS;
      while (Date.now() < until) {
        const s = unwrap(await api.GET("/coins/purchases/{purchase_id}", { params: { path: { purchase_id: purchase.id } } }));
        if (s.status === "completed") {
          setNote({ tone: "ok", text: `${formatCount(s.coins)} coins added to your wallet.` });
          loadWallet();
          return;
        }
        if (s.status === "failed") throw new Error(s.failure_reason === "declined" ? "The payment was declined." : "The payment did not go through.");
        await new Promise((res) => setTimeout(res, POLL_MS));
      }
      setNote({ tone: "ok", text: "Still waiting for the payment. Your coins will appear once it is confirmed." });
    } catch (e) {
      tab?.close();
      setNote({ tone: "bad", text: (e as Error).message });
    } finally {
      setBuying(null);
    }
  }

  return (
    <AppShell>
      <div className="page">
        <h1 className="page-h1">Coins</h1>
        <div className="coin-balance">
          <Icon name="toll" size={36} style={{ color: "var(--lp-accent)" }} />
          <div>
            <div className="muted small">Your balance</div>
            <b aria-live="polite">{balance === null ? "…" : formatCount(balance)}</b>
          </div>
        </div>
        <p className="muted small">Send coins as gifts on LIVE. Coins never expire. You must be 18 or older to buy them.</p>
        <div className="tabs" role="tablist" aria-label="Currency" onKeyDown={onTabListKeyDown}>
          {CURRENCIES.map((c) => (
            <button key={c} type="button" role="tab" className="tab" aria-selected={currency === c} tabIndex={currency === c ? 0 : -1} onClick={() => setCurrency(c)}>
              {c === "ETB" ? "Birr (ETB)" : "Dollars (USD)"}
            </button>
          ))}
        </div>
        {note ? (
          note.tone === "bad" ? (
            <ProblemNotice title="Purchase failed" detail={note.text} />
          ) : (
            <p className="sc-banner" role="status">
              <Icon name="check_circle" size={18} /> {note.text}
            </p>
          )
        ) : null}
        {packs && packs.length === 0 ? <p className="muted">No coin packs are priced in {currency} right now.</p> : null}
        <div role="tabpanel" aria-label={currency}>
          <ul className="coin-packs">
            {packs?.map((p) => (
              <li key={p.id}>
                <button type="button" className="coin-pack" disabled={buying !== null} onClick={() => void buy(p)}>
                  <Icon name="toll" style={{ color: "var(--lp-accent)" }} />
                  <b>
                    <span className="sr-only">Buy </span>
                    {formatCount(p.coins)}
                    <span className="sr-only"> coins for</span>
                  </b>
                  <span className="muted">{buying === p.id ? "Waiting for payment…" : money(p.price)}</span>
                </button>
              </li>
            ))}
          </ul>
        </div>
        <h2 className="an-card-h">History</h2>
        {history.length ? (
          <table className="an-table">
            <thead>
              <tr>
                <th scope="col">What</th>
                <th scope="col">Coins</th>
                <th scope="col">When</th>
              </tr>
            </thead>
            <tbody>
              {history.map((t) => (
                <tr key={t.id}>
                  <td>{KIND[t.kind]}</td>
                  <td>{t.coins > 0 ? `+${formatCount(t.coins)}` : `−${formatCount(-t.coins)}`}</td>
                  <td>{timeAgo(t.created_at)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : (
          <p className="muted">No coin activity yet.</p>
        )}
      </div>
    </AppShell>
  );
}
