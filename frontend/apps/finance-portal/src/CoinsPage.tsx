import { idempotencyKey, ProblemError, unwrap, type Schemas } from "@loop/api-client";
import { OpsNotice } from "@loop/ui/ops";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { useApi } from "./api";
import { formatMoney, minorDigits, toMinorUnits } from "./money";
import { FinanceShell } from "./Shell";

// F6 Coins and gifts ledger (ADR 0034): coins sold, money taken, money paid
// for coins still unspent (deferred revenue) per currency, coins held in
// wallets, LIVE gifts and the creators' share (ADR 0035), and the coin pack
// price list.
type Sales = Schemas["CoinCurrencySales"];
type Pack = Schemas["CoinPack"];

function describe(e: unknown): string {
  if (e instanceof ProblemError) {
    if (e.status === 409) return e.message || "An active pack of this size already exists in this currency. Retire it first.";
    if (e.status === 403) return `${e.message}. The price list needs the finance role and a sign-in with your authenticator app.`;
    return e.message;
  }
  return (e as Error).message;
}

export function CoinsPage() {
  const api = useApi();
  const [summary, setSummary] = useState<Schemas["CoinsSummary"] | null>(null);
  const [packs, setPacks] = useState<Pack[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const [s, p] = await Promise.all([api.GET("/finance/coins", {}), api.GET("/coins/packs", { params: { query: {} } })]);
      setSummary(unwrap(s));
      setPacks(unwrap(p).items);
    } catch (e) {
      setError(describe(e));
    }
  }, [api]);
  useEffect(() => {
    void load();
  }, [load]);

  async function retire(p: Pack) {
    setBusy(p.id);
    setError(null);
    try {
      unwrap(
        await api.POST("/finance/coin-packs/{pack_id}/retire", { params: { path: { pack_id: p.id }, header: { "Idempotency-Key": idempotencyKey() } } }),
      );
      setNotice(`Retired the ${p.coins.toLocaleString()}-coin pack at ${formatMoney(p.price.minor_units, p.price.currency)}.`);
      await load();
    } catch (e) {
      setError(describe(e));
    } finally {
      setBusy(null);
    }
  }

  const rows: Sales[] = summary?.currencies ?? [];
  const sum = (f: (r: Sales) => number) => (rows.length ? rows.map((r) => formatMoney(f(r), r.currency)).join(" · ") : "—");
  return (
    <FinanceShell crumb="Money in" title="Coins and gifts">
      {error ? <OpsNotice>{error}</OpsNotice> : null}
      {notice ? (
        <div className="op-card op-card-pad" role="status">
          {notice}
        </div>
      ) : null}
      <div className="op-grid op-kpis fi-kpis4">
        <div className="op-card op-kpi">
          <span className="kl">Coins sold</span>
          <span className="kv">{summary ? rows.reduce((n, r) => n + r.coins_sold, 0).toLocaleString() : "—"}</span>
          <span className="op-mono op-mu">{summary ? `${rows.reduce((n, r) => n + r.purchases, 0).toLocaleString()} purchases` : ""}</span>
        </div>
        <div className="op-card op-kpi">
          <span className="kl">Money taken</span>
          <span className="kv fi-amt">{sum((r) => r.gross)}</span>
          <span className="op-mono op-mu">before provider fees</span>
        </div>
        <div className="op-card op-kpi" data-variant="ink">
          <span className="kl">Unspent coin liability</span>
          <span className="kv fi-amt">{sum((r) => r.unspent)}</span>
          <span className="op-mono">deferred revenue</span>
        </div>
        <div className="op-card op-kpi">
          <span className="kl">Coins in wallets</span>
          <span className="kv">{summary ? summary.coins_outstanding.toLocaleString() : "—"}</span>
          <span className="op-mono op-mu">{summary ? `${summary.wallets.toLocaleString()} wallets` : ""}</span>
        </div>
      </div>

      <section className="op-card op-card-pad" aria-labelledby="gifts-h">
        <h2 id="gifts-h" className="op-h2">
          LIVE gifts
        </h2>
        <dl className="fi-dl">
          <dt>Gifts sent</dt>
          <dd className="op-num">{summary ? summary.gifts_sent.toLocaleString() : "—"}</dd>
          <dt>Coins spent on gifts</dt>
          <dd className="op-num">{summary ? summary.coins_spent.toLocaleString() : "—"}</dd>
          <dt>Creators' share, all time</dt>
          <dd className="op-num">{summary ? formatMoney(summary.creator_share, "USD") : "—"}</dd>
          <dt>Creator earnings on hold</dt>
          <dd className="op-num">
            {summary ? `${formatMoney(summary.earnings_on_hold, "USD")} · ${summary.diamonds_on_hold.toLocaleString()} diamonds` : "—"}
          </dd>
          <dt>Taken back after refunds</dt>
          <dd className="op-num">{summary ? `${summary.diamonds_reversed.toLocaleString()} diamonds` : "—"}</dd>
        </dl>
        <p className="op-mu" style={{ margin: 0, fontSize: 12.5 }}>
          1 diamond = 0.005 USD. Earnings leave the hold after 7 days and then show under Payees, ready for a payout. If the buyer's payment is refunded or charged back first, the gift is taken back.
        </p>
      </section>

      <section className="op-card" aria-labelledby="sales-h">
        <div className="op-row" style={{ padding: "12px 16px" }}>
          <h2 id="sales-h" className="op-h2">
            Sales by currency
          </h2>
        </div>
        <div className="fi-scroll" tabIndex={0} role="region" aria-label="Sales by currency table">
          <table className="op-table">
            <thead>
              <tr>
                <th>Currency</th>
                <th style={{ textAlign: "right" }}>Purchases</th>
                <th style={{ textAlign: "right" }}>Coins sold</th>
                <th style={{ textAlign: "right" }}>Money taken</th>
                <th style={{ textAlign: "right" }}>Unspent</th>
                <th style={{ textAlign: "right" }}>Refunds</th>
                <th style={{ textAlign: "right" }}>Chargebacks</th>
                <th style={{ textAlign: "right" }}>Paid back</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((r) => (
                <tr key={r.currency}>
                  <td className="op-mono">{r.currency}</td>
                  <td className="op-num">{r.purchases.toLocaleString()}</td>
                  <td className="op-num">{r.coins_sold.toLocaleString()}</td>
                  <td className="op-num">{formatMoney(r.gross, r.currency)}</td>
                  <td className="op-num">{formatMoney(r.unspent, r.currency)}</td>
                  <td className="op-num">{r.refunds.toLocaleString()}</td>
                  <td className="op-num">{r.chargebacks.toLocaleString()}</td>
                  <td className="op-num">{formatMoney(r.reversed, r.currency)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {summary && !rows.length ? <div className="op-empty">No coins sold yet.</div> : null}
      </section>

      <section className="op-card" aria-labelledby="packs-h">
        <div className="op-row" style={{ padding: "12px 16px" }}>
          <h2 id="packs-h" className="op-h2">
            Coin packs on sale
          </h2>
        </div>
        <div className="fi-scroll" tabIndex={0} role="region" aria-label="Coin packs table">
          <table className="op-table">
            <thead>
              <tr>
                <th>Currency</th>
                <th style={{ textAlign: "right" }}>Coins</th>
                <th style={{ textAlign: "right" }}>Price</th>
                <th style={{ textAlign: "right" }}>Per 100 coins</th>
                <th aria-label="Actions" />
              </tr>
            </thead>
            <tbody>
              {packs?.map((p) => (
                <tr key={p.id}>
                  <td className="op-mono">{p.price.currency}</td>
                  <td className="op-num">{p.coins.toLocaleString()}</td>
                  <td className="op-num">{formatMoney(p.price.minor_units, p.price.currency)}</td>
                  <td className="op-num">{formatMoney(Math.round((p.price.minor_units * 100) / p.coins), p.price.currency)}</td>
                  <td style={{ textAlign: "right" }}>
                    <button type="button" className="op-btn" disabled={busy === p.id} onClick={() => void retire(p)} aria-label={`Retire the ${p.coins} coin ${p.price.currency} pack`}>
                      Retire
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {packs && !packs.length ? <div className="op-empty">No packs on sale: users cannot buy coins.</div> : null}
        <div className="op-card-pad">
          <PackForm
            onCreated={async (p) => {
              setNotice(`Added ${p.coins.toLocaleString()} coins for ${formatMoney(p.price.minor_units, p.price.currency)}.`);
              await load();
            }}
          />
        </div>
      </section>
    </FinanceShell>
  );
}

function PackForm({ onCreated }: { onCreated: (p: Pack) => Promise<void> }) {
  const api = useApi();
  const [coins, setCoins] = useState("");
  const [amount, setAmount] = useState("");
  const [currency, setCurrency] = useState("ETB");
  const [key, setKey] = useState(idempotencyKey);
  const [busy, setBusy] = useState(false);
  const [touched, setTouched] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const cur = currency.trim().toUpperCase();
  const curOk = /^[A-Z]{3}$/.test(cur) && cur !== "XLC";
  const n = /^\d{1,7}$/.test(coins.trim()) ? Number(coins.trim()) : NaN;
  const minor = curOk ? toMinorUnits(amount, cur) : null;
  const errs = {
    coins: n >= 1 && n <= 1_000_000 ? "" : "Enter 1 to 1,000,000 coins.",
    amount: minor !== null ? "" : curOk ? `Enter a price above zero with at most ${minorDigits(cur)} decimal places.` : "",
    currency: curOk ? "" : "Use a three-letter ISO 4217 code.",
  };
  const valid = !Object.values(errs).some(Boolean);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setTouched(true);
    if (!valid || minor === null) return;
    setBusy(true);
    setError(null);
    try {
      const p = unwrap(
        await api.POST("/finance/coin-packs", { params: { header: { "Idempotency-Key": key } }, body: { coins: n, price: { currency: cur, minor_units: minor } } }),
      );
      setKey(idempotencyKey());
      setCoins("");
      setAmount("");
      setTouched(false);
      await onCreated(p);
    } catch (e) {
      setError(describe(e));
    } finally {
      setBusy(false);
    }
  }
  const err = (k: keyof typeof errs) => (touched && errs[k] ? <span className="op-err">{errs[k]}</span> : null);
  return (
    <form onSubmit={(e) => void submit(e)} noValidate className="op-grid op-form3" aria-labelledby="pack-form-h">
      <h3 id="pack-form-h" className="op-h2" style={{ gridColumn: "1 / -1", fontSize: 14 }}>
        Add a pack
      </h3>
      <label className="op-field">
        Coins
        <input className="op-input op-num" style={{ textAlign: "right" }} inputMode="numeric" value={coins} onChange={(e) => setCoins(e.target.value)} aria-invalid={touched && !!errs.coins} />
        {err("coins")}
      </label>
      <label className="op-field">
        Price
        <input className="op-input op-num" style={{ textAlign: "right" }} inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} aria-invalid={touched && !!errs.amount} />
        {err("amount")}
      </label>
      <label className="op-field">
        Currency
        <input className="op-input op-mono" maxLength={3} value={currency} onChange={(e) => setCurrency(e.target.value.toUpperCase())} aria-invalid={touched && !!errs.currency} />
        {err("currency")}
      </label>
      <div className="op-field">
        <span aria-hidden="true">&nbsp;</span>
        <button type="submit" className="op-btn" data-variant="ink" disabled={busy}>
          Add pack
        </button>
      </div>
      {error ? (
        <div style={{ gridColumn: "1 / -1" }}>
          <OpsNotice>{error}</OpsNotice>
        </div>
      ) : null}
    </form>
  );
}
