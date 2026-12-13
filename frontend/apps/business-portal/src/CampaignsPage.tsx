import { idempotencyKey, unwrap } from "@loop/api-client";
import { age, navigate, OpsNotice, useLocation } from "@loop/ui/ops";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { useApi } from "./api";
import { message, useAdsData } from "./data";
import { countriesLabel, day, FORMAT_LABEL, parseCountries, parseTags, REASON_LABEL, STATUS_LABEL, STATUS_TONE, type Campaign } from "./format";
import { formatMoney, toMinorUnits } from "./money";
import { AdsShell } from "./Shell";

// Every campaign, newest first, with pause and resume, and the form that
// submits a new campaign for review.
type Status = Campaign["status"];
const FILTERS: { id: Status | ""; label: string }[] = [
  { id: "", label: "All" },
  { id: "in_review", label: "In review" },
  { id: "approved", label: "Approved" },
  { id: "paused", label: "Paused" },
  { id: "rejected", label: "Rejected" },
];

export function CampaignsPage() {
  const api = useApi();
  const { advertisers, refresh } = useAdsData();
  const { query } = useLocation();
  const status = (FILTERS.find((f) => f.id === query.get("status"))?.id ?? "") as Status | "";
  const [items, setItems] = useState<Campaign[] | null>(null);
  const [next, setNext] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [adding, setAdding] = useState(false);
  const [done, setDone] = useState<string | null>(null);

  const load = useCallback(
    async (cursor?: string) => {
      try {
        const page = unwrap(await api.GET("/ads/campaigns", { params: { query: { status: status || undefined, limit: 50, cursor } } }));
        setItems((cur) => (cursor ? [...(cur ?? []), ...page.items] : page.items));
        setNext(page.next_cursor);
        setError(null);
      } catch (e) {
        setError(message(e));
      }
    },
    [api, status],
  );
  useEffect(() => {
    setItems(null);
    void load();
  }, [load]);

  function changed(c: Campaign, text: string) {
    setItems((cur) => {
      const list = cur ?? [];
      const out = list.some((x) => x.id === c.id) ? list.map((x) => (x.id === c.id ? c : x)) : [c, ...list];
      return status ? out.filter((x) => x.status === status) : out;
    });
    setDone(text);
    void refresh();
  }

  async function review(c: Campaign, decision: "pause" | "approve") {
    try {
      const out = unwrap(
        await api.POST("/ads/campaigns/{campaign_id}/review", {
          params: { path: { campaign_id: c.id }, header: { "Idempotency-Key": idempotencyKey() } },
          body: { decision },
        }),
      );
      changed(out, `${out.name}: ${STATUS_LABEL[out.status].toLowerCase()}.`);
    } catch (e) {
      setError(message(e));
    }
  }

  return (
    <AdsShell
      actions={
        <button type="button" className="op-btn" data-variant="ink" onClick={() => setAdding((v) => !v)} aria-expanded={adding}>
          New campaign
        </button>
      }
    >
      {error ? <OpsNotice>{error}</OpsNotice> : null}
      {done ? <OpsNotice tone="ok">{done}</OpsNotice> : null}
      {adding ? (
        <NewCampaign
          onCreated={(c) => {
            setAdding(false);
            changed(c, `${c.name} submitted for creative review.`);
          }}
        />
      ) : null}
      <section className="op-card" aria-labelledby="camp-h">
        <div className="op-row bp-head">
          <h2 id="camp-h" className="op-h2">
            Campaigns
          </h2>
          <span className="op-grow" />
          <label className="bp-inline">
            Show
            <select className="op-input" value={status} onChange={(e) => navigate(e.target.value ? `/campaigns?status=${e.target.value}` : "/campaigns")}>
              {FILTERS.map((f) => (
                <option key={f.id} value={f.id}>
                  {f.label}
                </option>
              ))}
            </select>
          </label>
        </div>
        <div className="bp-scroll" tabIndex={0} role="region" aria-label="Campaigns table">
          <table className="op-table">
            <thead>
              <tr>
                <th>Campaign</th>
                <th>Advertiser</th>
                <th>Format</th>
                <th>Audience</th>
                <th style={{ textAlign: "right" }}>Budget</th>
                <th>Dates</th>
                <th>Status</th>
                <th>
                  <span className="bp-sr">Actions</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {items?.map((c) => (
                <tr key={c.id}>
                  <td>
                    <strong>{c.name}</strong>
                    <div className="op-mu bp-small">submitted {age(c.created_at)}</div>
                  </td>
                  <td>{advertisers.get(c.advertiser_id)?.name ?? "—"}</td>
                  <td>{FORMAT_LABEL[c.format]}</td>
                  <td className="op-mono">
                    {countriesLabel(c.countries)} · {c.min_age}+
                  </td>
                  <td className="op-num">{formatMoney(c.budget.minor_units, c.budget.currency)}</td>
                  <td className="bp-nowrap">
                    {day(c.starts_on)} – {day(c.ends_on)}
                  </td>
                  <td>
                    <span className="op-pill" data-tone={STATUS_TONE[c.status]}>
                      {STATUS_LABEL[c.status]}
                    </span>
                    {c.review_reason ? (
                      <div className="op-mu bp-small" title={c.review_note || undefined}>
                        {REASON_LABEL[c.review_reason as keyof typeof REASON_LABEL] ?? c.review_reason}
                      </div>
                    ) : null}
                  </td>
                  <td className="bp-row-actions">
                    {c.status === "approved" ? (
                      <button type="button" className="op-btn" onClick={() => void review(c, "pause")} aria-label={`Pause ${c.name}`}>
                        Pause
                      </button>
                    ) : null}
                    {c.status === "paused" ? (
                      <button type="button" className="op-btn" onClick={() => void review(c, "approve")} aria-label={`Resume ${c.name}`}>
                        Resume
                      </button>
                    ) : null}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {items === null ? <div className="op-empty">Loading…</div> : null}
        {items?.length === 0 ? <div className="op-empty">No campaigns here.</div> : null}
        {next ? (
          <button type="button" className="op-btn bp-more" onClick={() => void load(next)}>
            Load more
          </button>
        ) : null}
      </section>
    </AdsShell>
  );
}

const today = () => new Date().toISOString().slice(0, 10);

/**
 * The new-campaign form. Ads ops pick the advertiser and type a video ID;
 * an advertiser on self-service (ADR 0044) picks one of their own videos.
 */
export function NewCampaign({ onCreated, own }: { onCreated: (c: Campaign) => void; own?: { videos: { id: string; caption: string }[] } }) {
  const api = useApi();
  const { advertisers } = useAdsData();
  const list = [...advertisers.values()].filter((a) => a.kyb_status !== "rejected").sort((a, b) => a.name.localeCompare(b.name));
  const [advertiser, setAdvertiser] = useState("");
  const [name, setName] = useState("");
  const [format, setFormat] = useState<Campaign["format"]>("spark");
  const [video, setVideo] = useState("");
  const [url, setUrl] = useState("https://");
  const [countries, setCountries] = useState("");
  const [minAge, setMinAge] = useState("18");
  const [excluded, setExcluded] = useState("");
  const [currency, setCurrency] = useState("USD");
  const [budget, setBudget] = useState("");
  const [starts, setStarts] = useState(today);
  const [ends, setEnds] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function submit(e: FormEvent) {
    e.preventDefault();
    const cc = parseCountries(countries);
    const cur = currency.trim().toUpperCase();
    const minor = /^[A-Z]{3}$/.test(cur) ? toMinorUnits(budget, cur) : null;
    if (!cc) return setError("Countries must be two-letter codes, separated by commas.");
    if (minor === null) return setError("Enter a budget amount and a three-letter currency code.");
    if (ends < starts) return setError("The end date must be on or after the start date.");
    setBusy(true);
    setError(null);
    try {
      const body = {
        name: name.trim(),
            format,
            video_id: video.trim(),
            landing_url: url.trim(),
            countries: cc,
            min_age: Number(minAge),
            excluded_tags: parseTags(excluded),
            budget: { currency: cur, minor_units: minor },
            starts_on: starts,
            ends_on: ends,
      };
      const headers = { header: { "Idempotency-Key": idempotencyKey() } };
      const out = own
        ? unwrap(await api.POST("/ads/me/campaigns", { params: headers, body }))
        : unwrap(await api.POST("/ads/campaigns", { params: headers, body: { ...body, advertiser_id: advertiser } }));
      onCreated(out);
    } catch (err) {
      setError(message(err));
      setBusy(false);
    }
  }

  return (
    <form className="op-card op-card-pad bp-form" onSubmit={(e) => void submit(e)} aria-labelledby="new-camp-h">
      <h2 id="new-camp-h" className="op-h2">
        New campaign
      </h2>
      <div className="bp-fields">
        {own ? null : (
          <label className="op-field">
            Advertiser
            <select className="op-input" required value={advertiser} onChange={(e) => setAdvertiser(e.target.value)}>
              <option value="">Choose…</option>
              {list.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name}
                </option>
              ))}
            </select>
          </label>
        )}
        <label className="op-field">
          Campaign name
          <input className="op-input" required maxLength={80} value={name} onChange={(e) => setName(e.target.value)} />
        </label>
        <label className="op-field">
          Format
          <select className="op-input" value={format} onChange={(e) => setFormat(e.target.value as Campaign["format"])}>
            {(Object.keys(FORMAT_LABEL) as Campaign["format"][]).map((f) => (
              <option key={f} value={f}>
                {FORMAT_LABEL[f]}
              </option>
            ))}
          </select>
        </label>
        {own ? (
          <label className="op-field">
            Video <small>one of your published videos</small>
            <select className="op-input" required value={video} onChange={(e) => setVideo(e.target.value)}>
              <option value="">Choose…</option>
              {own.videos.map((v) => (
                <option key={v.id} value={v.id}>
                  {v.caption || v.id.slice(0, 8)}
                </option>
              ))}
            </select>
          </label>
        ) : (
          <label className="op-field">
            Video ID <small>a published video of the advertiser&apos;s account</small>
            <input className="op-input op-mono" required pattern="[0-9a-fA-F-]{36}" value={video} onChange={(e) => setVideo(e.target.value)} />
          </label>
        )}
        <label className="op-field">
          Landing page <small>https only</small>
          <input className="op-input" type="url" required pattern="https://.+" maxLength={500} value={url} onChange={(e) => setUrl(e.target.value)} />
        </label>
        <label className="op-field">
          Countries <small>e.g. US, CA</small>
          <input className="op-input op-mono" required value={countries} onChange={(e) => setCountries(e.target.value)} />
        </label>
        <label className="op-field">
          Minimum age <small>18 or older</small>
          <input className="op-input" type="number" required min={18} max={99} value={minAge} onChange={(e) => setMinAge(e.target.value)} />
        </label>
        <label className="op-field">
          Brand safety <small>hashtags to keep the ad away from, e.g. #news, #crash</small>
          <input className="op-input" value={excluded} onChange={(e) => setExcluded(e.target.value)} />
        </label>
        <div className="bp-money">
          <label className="op-field">
            Budget
            <input className="op-input" required inputMode="decimal" value={budget} onChange={(e) => setBudget(e.target.value)} />
          </label>
          <label className="op-field">
            Currency
            <input className="op-input op-mono" required maxLength={3} value={currency} onChange={(e) => setCurrency(e.target.value)} />
          </label>
        </div>
        <label className="op-field">
          Starts
          <input className="op-input" type="date" required value={starts} onChange={(e) => setStarts(e.target.value)} />
        </label>
        <label className="op-field">
          Ends
          <input className="op-input" type="date" required min={starts} value={ends} onChange={(e) => setEnds(e.target.value)} />
        </label>
      </div>
      {error ? <p className="op-err">{error}</p> : null}
      <div className="op-row">
        <button type="submit" className="op-btn" data-variant="ink" disabled={busy}>
          Submit for review
        </button>
      </div>
    </form>
  );
}
