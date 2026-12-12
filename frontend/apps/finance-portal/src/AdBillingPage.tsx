import { idempotencyKey, ProblemError, unwrap, type Schemas } from "@loop/api-client";
import { useAuth } from "@loop/auth";
import { Icon } from "@loop/ui";
import { OpsNotice } from "@loop/ui/ops";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { useApi } from "./api";
import { formatMoney, minorDigits, toMinorUnits } from "./money";
import { FinanceShell } from "./Shell";

// Advertiser billing (ADR 0019 "Billing and categories"): prepaid money
// recorded from bank transfers, and credit lines set by one finance user
// and approved by another. No card details are ever collected.
type Advertiser = Schemas["Advertiser"];
type Billing = Schemas["AdvertiserBilling"];
type CreditRequest = Schemas["CreditLimitRequest"];

function describe(e: unknown): string {
  if (e instanceof ProblemError) {
    if (e.status === 403 && /different user|same user|requested/i.test(e.message)) return "You set this credit line, so another finance user must approve it.";
    if (e.status === 409) return e.message || "Already waiting for approval.";
    if (e.status === 422) return e.message;
    if (e.status === 403) return `${e.message}. Billing needs the finance role and a sign-in with your authenticator app.`;
  }
  return (e as Error).message;
}

export function AdBillingPage() {
  const api = useApi();
  const [advertisers, setAdvertisers] = useState<Advertiser[]>([]);
  const [selected, setSelected] = useState<string | null>(null);
  const [requests, setRequests] = useState<CreditRequest[]>([]);
  const [error, setError] = useState<string | null>(null);

  const loadRequests = useCallback(async () => {
    try {
      setRequests(unwrap(await api.GET("/ads/credit-limit-requests", { params: { query: { status: "pending", limit: 100 } } })).items);
    } catch (e) {
      setError(describe(e));
    }
  }, [api]);
  useEffect(() => {
    api
      .GET("/ads/advertisers", { params: { query: { limit: 100 } } })
      .then((r) => setAdvertisers(unwrap(r).items))
      .catch((e: Error) => setError(describe(e)));
    void loadRequests();
  }, [api, loadRequests]);

  const nameOf = (id: string) => advertisers.find((a) => a.id === id)?.name ?? id;
  const current = advertisers.find((a) => a.id === selected) ?? null;
  return (
    <FinanceShell crumb="Money in" title="Advertiser billing">
      {error ? <OpsNotice>{error}</OpsNotice> : null}
      <div className="op-grid op-split">
        <div className="op-grid">
          <section className="op-card" aria-labelledby="adv-h">
            <div className="op-row" style={{ padding: "12px 16px" }}>
              <h2 id="adv-h" className="op-h2">
                Advertisers
              </h2>
            </div>
            <div className="fi-scroll" tabIndex={0} role="region" aria-label="Advertisers table">
              <table className="op-table">
                <thead>
                  <tr>
                    <th>Advertiser</th>
                    <th>Category</th>
                    <th>Verification</th>
                    <th />
                  </tr>
                </thead>
                <tbody>
                  {advertisers.map((a) => (
                    <tr key={a.id} aria-selected={a.id === selected}>
                      <td>
                        <b>{a.name}</b>
                        <div className="op-mono op-mu" style={{ fontSize: 10.5 }}>
                          {a.country}
                          {a.licence_number ? ` · licence ${a.licence_number}` : ""}
                        </div>
                      </td>
                      <td>{a.category.replace("_", " ")}</td>
                      <td>
                        <span className="op-pill" data-tone={a.kyb_status === "verified" ? "ok" : "warn"}>
                          {a.kyb_status}
                        </span>
                      </td>
                      <td>
                        <button type="button" className="op-btn" onClick={() => setSelected(a.id)} aria-label={`Billing for ${a.name}`}>
                          Billing
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            {!advertisers.length ? <div className="op-empty">No advertisers yet.</div> : null}
          </section>
          {current ? <AdvertiserBilling key={current.id} advertiser={current} onRequested={() => void loadRequests()} /> : null}
        </div>
        <CreditApprovals requests={requests} nameOf={nameOf} onApproved={() => void loadRequests()} />
      </div>
    </FinanceShell>
  );
}

function AdvertiserBilling({ advertiser, onRequested }: { advertiser: Advertiser; onRequested: () => void }) {
  const api = useApi();
  const [billing, setBilling] = useState<Billing | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const load = useCallback(async () => {
    try {
      setBilling(unwrap(await api.GET("/ads/advertisers/{advertiser_id}/billing", { params: { path: { advertiser_id: advertiser.id } } })));
    } catch (e) {
      setError(describe(e));
    }
  }, [api, advertiser.id]);
  useEffect(() => {
    void load();
  }, [load]);

  return (
    <section className="op-card op-card-pad" aria-labelledby="bill-h">
      <h2 id="bill-h" className="op-h2">
        {advertiser.name}: money
      </h2>
      {error ? <OpsNotice>{error}</OpsNotice> : null}
      {notice ? <p role="status" style={{ margin: 0 }}>{notice}</p> : null}
      <div className="fi-scroll" tabIndex={0} role="region" aria-label={`${advertiser.name} billing table`}>
        <table className="op-table">
          <thead>
            <tr>
              <th>Currency</th>
              <th style={{ textAlign: "right" }}>Prepaid</th>
              <th style={{ textAlign: "right" }}>Credit line</th>
              <th style={{ textAlign: "right" }}>Reserved</th>
              <th style={{ textAlign: "right" }}>Spent</th>
              <th style={{ textAlign: "right" }}>Available</th>
            </tr>
          </thead>
          <tbody>
            {billing?.currencies.map((c) => (
              <tr key={c.currency}>
                <td className="op-mono">{c.currency}</td>
                <td className="op-num">{formatMoney(c.funds, c.currency)}</td>
                <td className="op-num">
                  {formatMoney(c.credit_limit, c.currency)}
                  {c.pending_credit_limit ? (
                    <div className="op-mu" style={{ fontSize: 11 }}>
                      {formatMoney(c.pending_credit_limit.limit.minor_units, c.currency)} awaiting approval
                    </div>
                  ) : null}
                </td>
                <td className="op-num">{formatMoney(c.reserved, c.currency)}</td>
                <td className="op-num">{formatMoney(c.spent, c.currency)}</td>
                <td className="op-num" style={{ fontWeight: 600 }}>
                  {formatMoney(c.available, c.currency)}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {billing && !billing.currencies.length ? <div className="op-empty">No money recorded yet.</div> : null}
      <MoneyForm
        title="Record a bank transfer"
        submitLabel="Record top-up"
        allowZero={false}
        extra="Bank reference"
        onSubmit={async (currency, minor, reference, key) => {
          unwrap(
            await api.POST("/ads/advertisers/{advertiser_id}/top-ups", {
              params: { path: { advertiser_id: advertiser.id }, header: { "Idempotency-Key": key } },
              body: { amount: { currency, minor_units: minor }, bank_reference: reference },
            }),
          );
          setNotice(`Recorded ${formatMoney(minor, currency)} for ${advertiser.name}.`);
          await load();
        }}
      />
      {advertiser.kyb_status === "verified" ? (
        <MoneyForm
          title="Set a credit line"
          submitLabel="Send for approval"
          allowZero
          onSubmit={async (currency, minor, _ref, key) => {
            unwrap(
              await api.POST("/ads/advertisers/{advertiser_id}/credit-limit-requests", {
                params: { path: { advertiser_id: advertiser.id }, header: { "Idempotency-Key": key } },
                body: { limit: { currency, minor_units: minor } },
              }),
            );
            setNotice(`Credit line of ${formatMoney(minor, currency)} sent for approval.`);
            onRequested();
            await load();
          }}
        />
      ) : (
        <p className="op-mu" style={{ margin: 0, fontSize: 12.5 }}>
          Credit lines are only for verified advertisers.
        </p>
      )}
    </section>
  );
}

function MoneyForm({
  title,
  submitLabel,
  allowZero,
  extra,
  onSubmit,
}: {
  title: string;
  submitLabel: string;
  allowZero: boolean;
  extra?: string;
  onSubmit: (currency: string, minor: number, extra: string, key: string) => Promise<void>;
}) {
  const [amount, setAmount] = useState("");
  const [currency, setCurrency] = useState("USD");
  const [ref, setRef] = useState("");
  const [key, setKey] = useState(idempotencyKey);
  const [busy, setBusy] = useState(false);
  const [touched, setTouched] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const cur = currency.trim().toUpperCase();
  const curOk = /^[A-Z]{3}$/.test(cur);
  const minor = curOk ? (allowZero && /^\s*0+(\.0*)?\s*$/.test(amount) ? 0 : toMinorUnits(amount, cur)) : null;
  const errs = {
    amount: minor !== null ? "" : curOk ? `Enter an amount${allowZero ? "" : " above zero"} with at most ${minorDigits(cur)} decimal places.` : "",
    currency: curOk ? "" : "Use a three-letter ISO 4217 code.",
    extra: !extra || ref.trim() ? "" : `Add the ${extra.toLowerCase()}.`,
  };
  const valid = !Object.values(errs).some(Boolean);
  const id = title.replace(/\W+/g, "-").toLowerCase();

  async function submit(e: FormEvent) {
    e.preventDefault();
    setTouched(true);
    if (!valid || minor === null) return;
    setBusy(true);
    setError(null);
    try {
      await onSubmit(cur, minor, ref.trim(), key);
      setKey(idempotencyKey());
      setAmount("");
      setRef("");
      setTouched(false);
    } catch (e) {
      setError(describe(e));
    } finally {
      setBusy(false);
    }
  }
  const err = (k: keyof typeof errs) => (touched && errs[k] ? <span className="op-err">{errs[k]}</span> : null);
  return (
    <form onSubmit={(e) => void submit(e)} noValidate className="op-grid op-form3" aria-labelledby={id}>
      <h3 id={id} className="op-h2" style={{ gridColumn: "1 / -1", fontSize: 14 }}>
        {title}
      </h3>
      <label className="op-field">
        Amount
        <input className="op-input op-num" style={{ textAlign: "right" }} inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} aria-invalid={touched && !!errs.amount} />
        {err("amount")}
      </label>
      <label className="op-field">
        Currency
        <input className="op-input op-mono" maxLength={3} value={currency} onChange={(e) => setCurrency(e.target.value.toUpperCase())} aria-invalid={touched && !!errs.currency} />
        {err("currency")}
      </label>
      {extra ? (
        <label className="op-field">
          {extra}
          <input className="op-input op-mono" maxLength={80} value={ref} onChange={(e) => setRef(e.target.value)} aria-invalid={touched && !!errs.extra} />
          {err("extra")}
        </label>
      ) : null}
      <div className="op-field">
        <span aria-hidden="true">&nbsp;</span>
        <button type="submit" className="op-btn" data-variant="ink" disabled={busy}>
          {submitLabel}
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

function CreditApprovals({ requests, nameOf, onApproved }: { requests: CreditRequest[]; nameOf: (id: string) => string; onApproved: () => void }) {
  const api = useApi();
  const { user } = useAuth();
  const me = user?.profile.sub;
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [keys] = useState(() => new Map<string, string>());

  async function approve(id: string) {
    setBusy(id);
    setError(null);
    try {
      let k = keys.get(id);
      if (!k) keys.set(id, (k = idempotencyKey()));
      unwrap(await api.POST("/ads/credit-limit-requests/{request_id}/approval", { params: { path: { request_id: id }, header: { "Idempotency-Key": k } } }));
      onApproved();
    } catch (e) {
      setError(describe(e));
    } finally {
      setBusy(null);
    }
  }

  return (
    <section className="op-card op-card-pad" aria-labelledby="credit-h" style={{ minHeight: 320 }}>
      <h2 id="credit-h" className="op-h2">
        Credit lines to approve
      </h2>
      {requests.map((r) => {
        const mine = r.requested_by === me;
        const label = `${nameOf(r.advertiser_id)}: ${formatMoney(r.limit.minor_units, r.limit.currency)}`;
        return (
          <div key={r.id} className="op-row" style={{ fontSize: 13 }}>
            <div className="op-grow">
              <b>{label}</b>
              <div className="op-mono op-mu" style={{ fontSize: 10.5 }}>
                {mine ? "set by you" : "set by another finance user"} · {new Date(r.created_at).toLocaleString()}
              </div>
            </div>
            {mine ? (
              <span className="op-pill" title="The person who set it can't approve it">
                Needs checker
              </span>
            ) : (
              <button type="button" className="op-btn" data-variant="accent" onClick={() => void approve(r.id)} disabled={busy === r.id} aria-label={`Approve ${label}`}>
                <Icon name="check" size={16} /> Approve
              </button>
            )}
          </div>
        );
      })}
      {!requests.length ? <div className="op-empty">Nothing waiting.</div> : null}
      {error ? <OpsNotice>{error}</OpsNotice> : null}
      <p className="op-mu" style={{ margin: "auto 0 0", fontSize: 12.5 }}>
        A credit line lets a verified advertiser run campaigns before paying. Another finance user must approve each change.
      </p>
    </section>
  );
}
