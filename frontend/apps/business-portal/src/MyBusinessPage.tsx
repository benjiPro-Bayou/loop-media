import { idempotencyKey, ProblemError, unwrap, type Schemas } from "@loop/api-client";
import { useAuth } from "@loop/auth";
import { OpsNotice, OpsShell } from "@loop/ui/ops";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { useApi } from "./api";
import { NewCampaign } from "./CampaignsPage";
import { message } from "./data";
import {
  BANNED,
  CATEGORY_LABEL,
  countriesLabel,
  day,
  FORMAT_LABEL,
  KYB_LABEL,
  KYB_TONE,
  LICENCE,
  STATUS_LABEL,
  STATUS_TONE,
  type Advertiser,
  type Campaign,
  type Category,
} from "./format";
import { formatMoney } from "./money";

// Advertiser self-service (ADR 0044): a Loop account signed in with MFA
// applies to advertise, follows its verification, submits campaigns for
// its own published videos and sees its ad money. Ads ops still verify the
// business and review every campaign; finance records bank top-ups.
type Billing = Schemas["AdvertiserBilling"];
type Video = Schemas["Video"];

export function MyBusinessPage() {
  const api = useApi();
  const { user, signOut } = useAuth();
  const [adv, setAdv] = useState<Advertiser | null | undefined>(undefined);
  const [campaigns, setCampaigns] = useState<Campaign[]>([]);
  const [billing, setBilling] = useState<Billing | null>(null);
  const [videos, setVideos] = useState<Video[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const a = await api.GET("/ads/me", {});
      if (a.response.status === 404) return setAdv(null);
      const mine = unwrap(a);
      setAdv(mine);
      const [c, b, me] = await Promise.all([
        api.GET("/ads/me/campaigns", { params: { query: { limit: 100 } } }).then(unwrap),
        api.GET("/ads/me/billing", {}).then(unwrap),
        api.GET("/users/me", {}).then(unwrap),
      ]);
      setCampaigns(c.items);
      setBilling(b);
      setVideos(unwrap(await api.GET("/users/{user_id}/videos", { params: { path: { user_id: me.id }, query: { limit: 50 } } })).items);
      setError(null);
    } catch (e) {
      setError(message(e));
    }
  }, [api]);
  useEffect(() => void load(), [load]);

  const name = (user?.profile.preferred_username as string | undefined) ?? "you";
  return (
    <OpsShell
      product="ADS"
      productLabel="Business · Advertise on Loop"
      nav={[{ section: "Your business", items: [{ href: "/", icon: "storefront", label: "Overview", current: true }] }]}
      crumb="Advertise on Loop"
      title={adv ? adv.name : "Advertise on Loop"}
      user={name}
      onSignOut={() => void signOut()}
    >
      {error ? <OpsNotice>{error}</OpsNotice> : null}
      {notice ? (
        <p className="op-notice" data-tone="ok" role="status">
          {notice}
        </p>
      ) : null}
      {adv === undefined ? <p className="op-mu">Loading…</p> : null}
      {adv === null ? (
        <Apply
          onDone={(a) => {
            setNotice("Thanks. Loop checks your business, usually within two working days; you can prepare campaigns meanwhile.");
            setAdv(a);
            void load();
          }}
        />
      ) : null}
      {adv ? (
        <>
          <div className="op-grid op-kpis bp-kpis">
            <div className="op-card op-kpi" data-variant="ink">
              <span className="kl">Business verification</span>
              <span className="kv">
                <span className="op-pill" data-tone={KYB_TONE[adv.kyb_status]}>
                  {KYB_LABEL[adv.kyb_status]}
                </span>
              </span>
              <span className="op-mono">{adv.kyb_note || (adv.kyb_status === "pending" ? "Loop is checking your business" : CATEGORY_LABEL[adv.category])}</span>
            </div>
            {(billing?.currencies.length ? billing.currencies : []).map((c) => (
              <div key={c.currency} className="op-card op-kpi">
                <span className="kl">Available to spend · {c.currency}</span>
                <span className="kv">{formatMoney(c.available, c.currency)}</span>
                <span className="op-mono op-mu">
                  funds {formatMoney(c.funds, c.currency)} · reserved {formatMoney(c.reserved, c.currency)} · spent {formatMoney(c.spent, c.currency)}
                </span>
              </div>
            ))}
            {billing && billing.currencies.length === 0 ? (
              <div className="op-card op-kpi">
                <span className="kl">Ad funds</span>
                <span className="kv">—</span>
                <span className="op-mono op-mu">Pay by bank transfer quoting {adv.id.slice(0, 8).toUpperCase()}; finance adds it here.</span>
              </div>
            ) : null}
          </div>
          <section className="op-card" aria-labelledby="my-camp-h">
            <div className="op-row op-card-pad">
              <h2 id="my-camp-h" className="op-h2 op-grow">
                Your campaigns
              </h2>
              {adv.kyb_status !== "rejected" ? (
                <button type="button" className="op-btn" data-variant="ink" onClick={() => setCreating((v) => !v)}>
                  {creating ? "Close" : "New campaign"}
                </button>
              ) : null}
            </div>
            {campaigns.length ? (
              <table className="op-table">
                <thead>
                  <tr>
                    <th scope="col">Campaign</th>
                    <th scope="col">Status</th>
                    <th scope="col">Countries</th>
                    <th scope="col">Dates</th>
                    <th scope="col" className="op-num">
                      Budget
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {campaigns.map((c) => (
                    <tr key={c.id}>
                      <td>
                        <strong>{c.name}</strong>
                        <div className="op-mu">{FORMAT_LABEL[c.format]}</div>
                      </td>
                      <td>
                        <span className="op-pill" data-tone={STATUS_TONE[c.status]}>
                          {STATUS_LABEL[c.status]}
                        </span>
                        {c.review_note ? <div className="op-mu">{c.review_note}</div> : null}
                      </td>
                      <td className="op-mono">{countriesLabel(c.countries)}</td>
                      <td className="op-mono">
                        {day(c.starts_on)} – {day(c.ends_on)}
                      </td>
                      <td className="op-num op-mono">{formatMoney(c.budget.minor_units, c.budget.currency)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            ) : (
              <p className="op-mu op-card-pad">No campaigns yet. A campaign promotes one of your published videos.</p>
            )}
          </section>
          {creating ? (
            videos.length ? (
              <NewCampaign
                own={{ videos: videos.map((v) => ({ id: v.id, caption: v.caption })) }}
                onCreated={(c) => {
                  setCreating(false);
                  setNotice(`“${c.name}” is in review. Loop checks every ad before it runs.`);
                  void load();
                }}
              />
            ) : (
              <OpsNotice>Post a video on Loop first: campaigns promote your own published videos.</OpsNotice>
            )
          ) : null}
        </>
      ) : null}
    </OpsShell>
  );
}

function Apply({ onDone }: { onDone: (a: Advertiser) => void }) {
  const api = useApi();
  const [name, setName] = useState("");
  const [category, setCategory] = useState<Category>("retail");
  const [country, setCountry] = useState("");
  const [licence, setLicence] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      onDone(
        unwrap(
          await api.POST("/ads/me", {
            params: { header: { "Idempotency-Key": idempotencyKey() } },
            body: { name: name.trim(), category, country: country.trim().toUpperCase(), licence_number: LICENCE.includes(category) ? licence.trim() : undefined },
          }),
        ),
      );
    } catch (err) {
      setError(err instanceof ProblemError ? message(err) : (err as Error).message);
      setBusy(false);
    }
  }
  return (
    <form className="op-card op-card-pad bp-form" onSubmit={(e) => void submit(e)} aria-labelledby="apply-h">
      <h2 id="apply-h" className="op-h2">
        Advertise your business on Loop
      </h2>
      <p className="op-mu">Promote your own Loop videos to people 18 and over. Tell us about your business; Loop verifies it before your ads run.</p>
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
        <label className="op-field">
          Country <small>two letters, e.g. ET</small>
          <input className="op-input op-mono" required pattern="[A-Za-z]{2}" maxLength={2} value={country} onChange={(e) => setCountry(e.target.value)} />
        </label>
        {LICENCE.includes(category) ? (
          <label className="op-field">
            Licence number <small>from your financial regulator</small>
            <input className="op-input" required maxLength={60} value={licence} onChange={(e) => setLicence(e.target.value)} />
          </label>
        ) : null}
      </div>
      {error ? <p className="op-err">{error}</p> : null}
      <div className="op-row">
        <button type="submit" className="op-btn" data-variant="ink" disabled={busy}>
          Apply
        </button>
      </div>
    </form>
  );
}
