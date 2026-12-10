import { idempotencyKey, ProblemError, unwrap, type Schemas } from "@loop/api-client";
import { useAuth } from "@loop/auth";
import { Icon } from "@loop/ui";
import { OpsAvatar, OpsNotice } from "@loop/ui/ops";
import { useEffect, useState, type FormEvent } from "react";
import { useApi } from "./api";
import { formatMoney, minorDigits, toMinorUnits } from "./money";
import { FinanceShell } from "./Shell";

// Ledger · Payouts, after the design's F2 settlement run: KPI tiles, a line
// items table and an approvals panel with maker-checker. The table lists
// the latest payouts (GET /payouts); settlement runs and bank files wait
// for the bank connectors (ADR 0018).
type Payout = Schemas["Payout"];
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

const STATUS: Record<Payout["status"], { label: string; tone?: "ok" | "warn" }> = {
  pending_approval: { label: "Awaiting approval", tone: "warn" },
  approved: { label: "Approved", tone: "ok" },
  sent: { label: "Sent", tone: "ok" },
  settled: { label: "Settled", tone: "ok" },
  failed: { label: "Failed" },
};

function describe(e: unknown): string {
  if (e instanceof ProblemError) {
    if (e.status === 403 && /different user/i.test(e.message)) return "You requested this payout, so another finance user must approve it.";
    if (e.status === 409) return "This payout is not awaiting approval any more.";
    if (e.status === 403) return `${e.message}. Payouts need the finance role and a sign-in with your authenticator app.`;
  }
  return (e as Error).message;
}

export function PayoutsPage() {
  const api = useApi();
  const { user } = useAuth();
  const me = user?.profile.sub;
  const name = (user?.profile.preferred_username as string | undefined) ?? "finance";
  const [payouts, setPayouts] = useState<Payout[]>([]);
  const [loadError, setLoadError] = useState<string | null>(null);
  const upsert = (p: Payout) => setPayouts((prev) => [p, ...prev.filter((x) => x.id !== p.id)]);
  useEffect(() => {
    // The latest payouts, plus every one still waiting for a checker.
    Promise.all([
      api.GET("/payouts", { params: { query: { limit: 50 } } }),
      api.GET("/payouts", { params: { query: { status: "pending_approval", limit: 100 } } }),
    ])
      .then(([all, waiting]) => {
        const seen = new Map<string, Payout>();
        for (const p of [...unwrap(all).items, ...unwrap(waiting).items]) seen.set(p.id, p);
        setPayouts((cur) => {
          for (const p of cur) seen.set(p.id, p);
          return [...seen.values()].sort((a, b) => b.created_at.localeCompare(a.created_at));
        });
      })
      .catch((e: Error) => setLoadError(e.message));
  }, [api]);

  const pending = payouts.filter((p) => p.status === "pending_approval");
  const byCurrency = (list: Payout[]) =>
    Object.entries(list.reduce<Record<string, number>>((a, p) => ({ ...a, [p.amount.currency]: (a[p.amount.currency] ?? 0) + p.amount.minor_units }), {}))
      .map(([c, m]) => formatMoney(m, c))
      .join(" · ") || "—";

  return (
    <FinanceShell crumb="Payouts" title="Creator payouts">
      {loadError ? <OpsNotice>Could not load payouts: {loadError}</OpsNotice> : null}
      <div className="op-grid op-kpis">
        <div className="op-card op-kpi">
          <span className="kl">Latest payouts</span>
          <span className="kv">{payouts.length}</span>
        </div>
        <div className="op-card op-kpi">
          <span className="kl">Awaiting approval</span>
          <span className="kv">{pending.length}</span>
          <span className="op-mono op-mu">{byCurrency(pending)}</span>
        </div>
        <div className="op-card op-kpi" data-variant="ink">
          <span className="kl">Approved to send</span>
          <span className="kv">{byCurrency(payouts.filter((p) => p.status === "approved"))}</span>
        </div>
      </div>
      <div className="op-grid op-split">
        <div className="op-grid">
          <RequestPayout onCreated={upsert} />
          <section className="op-card" aria-labelledby="items-h">
            <div className="op-row" style={{ padding: "12px 16px" }}>
              <h2 id="items-h" className="op-h2">
                Line items
              </h2>
            </div>
            <div className="fi-scroll" tabIndex={0} role="region" aria-label="Line items table">
            <table className="op-table">
              <thead>
                <tr>
                  <th>Payee</th>
                  <th>Reference</th>
                  <th style={{ textAlign: "right" }}>Net</th>
                  <th>Status</th>
                </tr>
              </thead>
              <tbody>
                {payouts.map((p) => (
                  <tr key={p.id}>
                    <td>
                      <div className="op-mono" style={{ fontSize: 11.5 }}>{p.payee_id}</div>
                      <div className="op-mono op-mu" style={{ fontSize: 10.5 }}>payout {p.id}</div>
                    </td>
                    <td>{p.reference}</td>
                    <td className="op-num" style={{ fontWeight: 600 }}>{formatMoney(p.amount.minor_units, p.amount.currency)}</td>
                    <td>
                      <span className="op-pill" data-tone={STATUS[p.status].tone}>
                        {STATUS[p.status].label}
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            </div>
            {!payouts.length ? <div className="op-empty">No payouts yet.</div> : null}
          </section>
        </div>
        <Approvals payouts={payouts} me={me} myName={name} onApproved={upsert} />
      </div>
    </FinanceShell>
  );
}

function RequestPayout({ onCreated }: { onCreated: (p: Payout) => void }) {
  const api = useApi();
  const [payee, setPayee] = useState("");
  const [amount, setAmount] = useState("");
  const [currency, setCurrency] = useState("USD");
  const [reference, setReference] = useState("");
  const [key, setKey] = useState(idempotencyKey);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [touched, setTouched] = useState(false);

  const cur = currency.trim().toUpperCase();
  const curOk = /^[A-Z]{3}$/.test(cur);
  const minor = curOk ? toMinorUnits(amount, cur) : null;
  const errs = {
    payee: UUID.test(payee.trim()) ? "" : "Enter the payee's user ID.",
    amount: minor ? "" : curOk ? `Enter an amount above zero with at most ${minorDigits(cur)} decimal places.` : "",
    currency: curOk ? "" : "Use a three-letter ISO 4217 code.",
    reference: reference.trim() ? "" : "Add a reference the payee will see.",
  };
  const valid = !Object.values(errs).some(Boolean);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setTouched(true);
    if (!valid || !minor) return;
    setBusy(true);
    setError(null);
    try {
      const p = unwrap(
        await api.POST("/payouts", {
          params: { header: { "Idempotency-Key": key } },
          body: { payee_id: payee.trim(), amount: { currency: cur, minor_units: minor }, reference: reference.trim() },
        }),
      );
      onCreated(p);
      setKey(idempotencyKey());
      setPayee("");
      setAmount("");
      setReference("");
      setTouched(false);
    } catch (e) {
      setError(describe(e));
    } finally {
      setBusy(false);
    }
  }

  const err = (k: keyof typeof errs) => (touched && errs[k] ? <span className="op-err">{errs[k]}</span> : null);
  return (
    <section className="op-card op-card-pad" aria-labelledby="req-h">
      <h2 id="req-h" className="op-h2">
        Request a payout
      </h2>
      <form onSubmit={(e) => void submit(e)} noValidate className="op-grid op-form3">
        <label className="op-field">
          Payee user ID
          <input className="op-input op-mono" value={payee} onChange={(e) => setPayee(e.target.value)} placeholder="0b9a2c6e-3c55-4f1c-9a43-2f0f3b6d9a10" aria-invalid={touched && !!errs.payee} />
          {err("payee")}
        </label>
        <label className="op-field">
          Amount
          <input className="op-input op-num" style={{ textAlign: "right" }} inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} placeholder="1284.60" aria-invalid={touched && !!errs.amount} />
          {err("amount")}
        </label>
        <label className="op-field">
          Currency
          <input className="op-input op-mono" maxLength={3} value={currency} onChange={(e) => setCurrency(e.target.value.toUpperCase())} aria-invalid={touched && !!errs.currency} />
          {err("currency")}
        </label>
        <label className="op-field" style={{ gridColumn: "1 / 3" }}>
          Reference
          <input className="op-input" maxLength={140} value={reference} onChange={(e) => setReference(e.target.value)} placeholder="Weekly creator payout" aria-invalid={touched && !!errs.reference} />
          {err("reference")}
        </label>
        <div className="op-field">
          <span aria-hidden="true">&nbsp;</span>
          <button type="submit" className="op-btn" data-variant="ink" disabled={busy}>
            Request
          </button>
        </div>
      </form>
      {error ? <OpsNotice>{error}</OpsNotice> : null}
      <p className="op-mu" style={{ margin: 0, fontSize: 12.5 }}>
        The amount is held from the payee's balance in the ledger. Nothing is sent until a different finance user approves it.
      </p>
    </section>
  );
}

function Approvals({ payouts, me, myName, onApproved }: { payouts: Payout[]; me?: string; myName: string; onApproved: (p: Payout) => void }) {
  const api = useApi();
  const [id, setId] = useState("");
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  // One key per payout approval, kept across retries.
  const [keys] = useState(() => new Map<string, string>());

  async function approve(payoutId: string) {
    setBusy(payoutId);
    setError(null);
    try {
      let k = keys.get(payoutId);
      if (!k) keys.set(payoutId, (k = idempotencyKey()));
      const p = unwrap(await api.POST("/payouts/{payout_id}/approve", { params: { path: { payout_id: payoutId }, header: { "Idempotency-Key": k } } }));
      onApproved(p);
      setId("");
    } catch (e) {
      setError(describe(e));
    } finally {
      setBusy(null);
    }
  }

  const awaiting = payouts.filter((p) => p.status === "pending_approval");
  return (
    <section className="op-card op-card-pad" aria-labelledby="appr-h" style={{ minHeight: 320 }}>
      <h2 id="appr-h" className="op-h2">
        Approvals
      </h2>
      {awaiting.map((p) => {
        const mine = p.requested_by === me;
        return (
          <div key={p.id} className="op-row" style={{ fontSize: 13 }}>
            <OpsAvatar name={mine ? myName : "finance"} />
            <div className="op-grow">
              <b>{mine ? `${myName} (you)` : "Another finance user"}</b> <span className="op-mu">prepared</span>
              <div className="op-mono op-mu" style={{ fontSize: 10.5 }}>
                {formatMoney(p.amount.minor_units, p.amount.currency)} · {new Date(p.created_at).toLocaleString()}
              </div>
            </div>
            {mine ? (
              <span className="op-pill" title="The requester can't approve their own payout">
                Needs checker
              </span>
            ) : (
              <button type="button" className="op-btn" data-variant="accent" onClick={() => void approve(p.id)} disabled={busy === p.id}>
                <Icon name="check" size={16} /> Approve
              </button>
            )}
          </div>
        );
      })}
      <form
        className="op-grid"
        style={{ gap: 6 }}
        onSubmit={(e) => {
          e.preventDefault();
          if (UUID.test(id.trim())) void approve(id.trim());
        }}
      >
        <label className="op-field">
          Approve a payout by ID
          <input className="op-input op-mono" value={id} onChange={(e) => setId(e.target.value)} placeholder="2f4e6a8c-0b1d-4e3f-a5b7-c9d1e3f5a7b9" />
        </label>
        <button type="submit" className="op-btn" data-variant="accent" disabled={!UUID.test(id.trim()) || !!busy}>
          <Icon name="check" size={16} /> Approve payout
        </button>
      </form>
      {error ? <OpsNotice>{error}</OpsNotice> : null}
      <p className="op-mu" style={{ margin: "auto 0 0", fontSize: 12.5 }}>
        Every payout needs an approver besides the person who requested it. The requester can't approve their own payout.
      </p>
    </section>
  );
}
