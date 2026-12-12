import { idempotencyKey, unwrap, type Schemas } from "@loop/api-client";
import { age, navigate, OpsNotice, useLocation } from "@loop/ui/ops";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { useApi } from "./api";
import { message, useAdsData } from "./data";
import { BANNED, CATEGORY_LABEL, KYB_LABEL, KYB_TONE, LICENCE, RESTRICTED, type Advertiser, type Category } from "./format";
import { formatMoney } from "./money";
import { AdsShell } from "./Shell";

// Advertisers and business verification (KYB). An advertiser is a business
// tied to the Loop account whose own published videos it may promote.
type Kyb = Advertiser["kyb_status"];
const FILTERS: { id: Kyb | ""; label: string }[] = [
  { id: "", label: "All" },
  { id: "pending", label: "KYB pending" },
  { id: "verified", label: "Verified" },
  { id: "rejected", label: "Rejected" },
];

export function AdvertisersPage() {
  const api = useApi();
  const { refresh } = useAdsData();
  const { query } = useLocation();
  const kyb = (FILTERS.find((f) => f.id === query.get("kyb"))?.id ?? "") as Kyb | "";
  const [items, setItems] = useState<Advertiser[] | null>(null);
  const [next, setNext] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [adding, setAdding] = useState(false);
  const [done, setDone] = useState<string | null>(null);

  const load = useCallback(
    async (cursor?: string) => {
      try {
        const page = unwrap(await api.GET("/ads/advertisers", { params: { query: { kyb_status: kyb || undefined, limit: 50, cursor } } }));
        setItems((cur) => (cursor ? [...(cur ?? []), ...page.items] : page.items));
        setNext(page.next_cursor);
        setError(null);
      } catch (e) {
        setError(message(e));
      }
    },
    [api, kyb],
  );
  useEffect(() => {
    setItems(null);
    void load();
  }, [load]);

  function changed(a: Advertiser, text: string) {
    setItems((cur) => {
      const list = cur ?? [];
      const has = list.some((x) => x.id === a.id);
      const out = has ? list.map((x) => (x.id === a.id ? a : x)) : [a, ...list];
      return kyb ? out.filter((x) => x.kyb_status === kyb) : out;
    });
    setDone(text);
    void refresh();
  }

  return (
    <AdsShell
      actions={
        <button type="button" className="op-btn" data-variant="ink" onClick={() => setAdding((v) => !v)} aria-expanded={adding}>
          Register advertiser
        </button>
      }
    >
      {error ? <OpsNotice>Could not load advertisers: {error}</OpsNotice> : null}
      {done ? <OpsNotice tone="ok">{done}</OpsNotice> : null}
      {adding ? (
        <NewAdvertiser
          onCreated={(a) => {
            setAdding(false);
            changed(a, `${a.name} registered. Verify the business (KYB) before approving its campaigns.`);
          }}
        />
      ) : null}
      <section className="op-card" aria-labelledby="adv-h">
        <div className="op-row bp-head">
          <h2 id="adv-h" className="op-h2">
            Advertisers
          </h2>
          <span className="op-grow" />
          <label className="bp-inline">
            Show
            <select className="op-input" value={kyb} onChange={(e) => navigate(e.target.value ? `/advertisers?kyb=${e.target.value}` : "/advertisers")}>
              {FILTERS.map((f) => (
                <option key={f.id} value={f.id}>
                  {f.label}
                </option>
              ))}
            </select>
          </label>
        </div>
        <div className="bp-scroll" tabIndex={0} role="region" aria-label="Advertisers table">
          <table className="op-table">
            <thead>
              <tr>
                <th>Advertiser</th>
                <th>Category</th>
                <th>Country</th>
                <th>Loop account</th>
                <th>Registered</th>
                <th>Status</th>
                <th>
                  <span className="bp-sr">Actions</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {items?.map((a) => (
                <AdvertiserRow key={a.id} a={a} onChanged={changed} />
              ))}
            </tbody>
          </table>
        </div>
        {items === null ? <div className="op-empty">Loading…</div> : null}
        {items?.length === 0 ? <div className="op-empty">No advertisers here.</div> : null}
        {next ? (
          <button type="button" className="op-btn bp-more" onClick={() => void load(next)}>
            Load more
          </button>
        ) : null}
      </section>
    </AdsShell>
  );
}

function AdvertiserRow({ a, onChanged }: { a: Advertiser; onChanged: (a: Advertiser, text: string) => void }) {
  const api = useApi();
  const [deciding, setDeciding] = useState<"verified" | "rejected" | null>(null);
  const [money, setMoney] = useState(false);
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function decide(e: FormEvent) {
    e.preventDefault();
    if (!deciding) return;
    setBusy(true);
    setError(null);
    try {
      const out = unwrap(
        await api.POST("/ads/advertisers/{advertiser_id}/kyb", {
          params: { path: { advertiser_id: a.id }, header: { "Idempotency-Key": idempotencyKey() } },
          body: { status: deciding, note: note.trim() || undefined },
        }),
      );
      setDeciding(null);
      setNote("");
      onChanged(out, `${out.name}: ${KYB_LABEL[out.kyb_status].toLowerCase()}.`);
    } catch (err) {
      setError(message(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <tr data-account={a.account_id}>
        <td>
          <strong>{a.name}</strong>
          {a.licence_number ? <div className="op-mono op-mu bp-id">licence {a.licence_number}</div> : null}
        </td>
        <td>
          {CATEGORY_LABEL[a.category]}
          {RESTRICTED.includes(a.category) ? (
            <span className="op-pill bp-ml" data-tone="warn">
              Restricted
            </span>
          ) : null}
        </td>
        <td className="op-mono">{a.country}</td>
        <td className="op-mono bp-id" title={a.account_id}>
          {a.account_id.slice(0, 8)}
        </td>
        <td className="op-mu">{age(a.created_at)}</td>
        <td>
          <span className="op-pill" data-tone={KYB_TONE[a.kyb_status]} title={a.kyb_note || undefined}>
            {KYB_LABEL[a.kyb_status]}
          </span>
        </td>
        <td className="bp-row-actions">
          <button type="button" className="op-btn" onClick={() => setMoney((v) => !v)} aria-expanded={money} aria-label={`Money for ${a.name}`}>
            Money
          </button>
          {a.kyb_status !== "verified" ? (
            <button type="button" className="op-btn" onClick={() => setDeciding("verified")} aria-label={`Verify ${a.name}`}>
              Verify
            </button>
          ) : null}
          {a.kyb_status !== "rejected" ? (
            <button type="button" className="op-btn" onClick={() => setDeciding("rejected")} aria-label={`Reject ${a.name}`}>
              Reject
            </button>
          ) : null}
        </td>
      </tr>
      {money ? (
        <tr className="bp-subrow">
          <td colSpan={7}>
            <AdvertiserMoney a={a} />
          </td>
        </tr>
      ) : null}
      {deciding ? (
        <tr className="bp-subrow">
          <td colSpan={7}>
            <form className="op-row bp-kyb" onSubmit={(e) => void decide(e)} aria-label={`KYB decision for ${a.name}`}>
              <label className="op-field op-grow">
                {deciding === "verified" ? "What was checked" : "Why it was rejected"} <small>kept with the decision</small>
                <input className="op-input" value={note} maxLength={500} onChange={(e) => setNote(e.target.value)} />
              </label>
              <button type="submit" className="op-btn" data-variant="ink" disabled={busy}>
                {deciding === "verified" ? "Confirm verified" : "Confirm rejected"}
              </button>
              <button type="button" className="op-btn" onClick={() => setDeciding(null)}>
                Cancel
              </button>
              {error ? <p className="op-err">{error}</p> : null}
            </form>
          </td>
        </tr>
      ) : null}
    </>
  );
}

function NewAdvertiser({ onCreated }: { onCreated: (a: Advertiser) => void }) {
  const api = useApi();
  const [name, setName] = useState("");
  const [category, setCategory] = useState<Category>("retail");
  const [country, setCountry] = useState("");
  const [account, setAccount] = useState("");
  const [licence, setLicence] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const out = unwrap(
        await api.POST("/ads/advertisers", {
          params: { header: { "Idempotency-Key": idempotencyKey() } },
          body: {
            name: name.trim(),
            category,
            country: country.trim().toUpperCase(),
            account_id: account.trim(),
            licence_number: LICENCE.includes(category) ? licence.trim() : undefined,
          },
        }),
      );
      onCreated(out);
    } catch (err) {
      setError(message(err));
      setBusy(false);
    }
  }

  return (
    <form className="op-card op-card-pad bp-form" onSubmit={(e) => void submit(e)} aria-labelledby="new-adv-h">
      <h2 id="new-adv-h" className="op-h2">
        Register advertiser
      </h2>
      <div className="bp-fields">
        <label className="op-field">
          Business name
          <input className="op-input" required maxLength={80} value={name} onChange={(e) => setName(e.target.value)} />
        </label>
        <label className="op-field">
          Category
          <select className="op-input" value={category} onChange={(e) => setCategory(e.target.value as Category)}>
            {(Object.keys(CATEGORY_LABEL) as Category[])
              .filter((c) => !BANNED.includes(c))
              .map((c) => (
              <option key={c} value={c}>
                {CATEGORY_LABEL[c]}
              </option>
            ))}
          </select>
        </label>
        {LICENCE.includes(category) ? (
          <label className="op-field">
            Licence number <small>from the financial regulator, checked at KYB</small>
            <input className="op-input op-mono" required maxLength={60} value={licence} onChange={(e) => setLicence(e.target.value)} />
          </label>
        ) : null}
        <label className="op-field">
          Country <small>two-letter code, e.g. US</small>
          <input className="op-input" required pattern="[A-Za-z]{2}" maxLength={2} value={country} onChange={(e) => setCountry(e.target.value)} />
        </label>
        <label className="op-field">
          Loop account ID <small>the account whose videos it promotes</small>
          <input
            className="op-input op-mono"
            required
            pattern="[0-9a-fA-F-]{36}"
            value={account}
            onChange={(e) => setAccount(e.target.value)}
          />
        </label>
      </div>
      {error ? <p className="op-err">{error}</p> : null}
      <div className="op-row">
        <button type="submit" className="op-btn" data-variant="ink" disabled={busy}>
          Register
        </button>
      </div>
    </form>
  );
}

type Billing = Schemas["AdvertiserBilling"];

// Read-only view of the advertiser's money (ADR 0019 "Billing and
// categories"); finance records top-ups and credit lines in its portal.
function AdvertiserMoney({ a }: { a: Advertiser }) {
  const api = useApi();
  const [billing, setBilling] = useState<Billing | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    api
      .GET("/ads/advertisers/{advertiser_id}/billing", { params: { path: { advertiser_id: a.id } } })
      .then((r) => setBilling(unwrap(r)))
      .catch((err: unknown) => setError(message(err)));
  }, [api, a.id]);
  if (error) return <p className="op-err">{error}</p>;
  if (!billing) return <p className="op-mu">Loading…</p>;
  if (!billing.currencies.length)
    return <p className="op-mu">No money recorded yet. Campaigns are approved only once finance has recorded a bank transfer or a credit line.</p>;
  return (
    <section className="bp-money" aria-label={`Billing for ${a.name}`}>
      {billing.currencies.map((c) => (
        <div key={c.currency} className="op-row">
          <span className="op-mono">{c.currency}</span>
          <span>
            Prepaid <b>{formatMoney(c.funds, c.currency)}</b>
          </span>
          <span>
            Credit line <b>{formatMoney(c.credit_limit, c.currency)}</b>
            {c.pending_credit_limit ? ` (${formatMoney(c.pending_credit_limit.limit.minor_units, c.currency)} awaiting approval)` : ""}
          </span>
          <span>
            Reserved <b>{formatMoney(c.reserved, c.currency)}</b>
          </span>
          <span>
            Spent <b>{formatMoney(c.spent, c.currency)}</b>
          </span>
          <span>
            Available <b>{formatMoney(c.available, c.currency)}</b>
          </span>
        </div>
      ))}
    </section>
  );
}
