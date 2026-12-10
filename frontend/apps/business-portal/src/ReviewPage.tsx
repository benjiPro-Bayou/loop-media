import { idempotencyKey, unwrap, type Schemas } from "@loop/api-client";
import { Icon } from "@loop/ui";
import { age, OpsLink, OpsNotice } from "@loop/ui/ops";
import { useCallback, useEffect, useState } from "react";
import { useApi } from "./api";
import { message, useAdsData } from "./data";
import { CATEGORY_LABEL, countriesLabel, day, FORMAT_LABEL, KYB_LABEL, REASON_LABEL, RESTRICTED, type Campaign, type Reason } from "./format";
import { formatMoney } from "./money";
import { Player } from "./Player";
import { AdsShell } from "./Shell";

// Creative review: campaigns waiting for a decision, oldest first. Each
// card plays the promoted video; approval needs a KYB-verified advertiser.
const PAGE = 24;

export function ReviewPage() {
  const api = useApi();
  const { refresh } = useAdsData();
  const [items, setItems] = useState<Campaign[] | null>(null);
  const [next, setNext] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState<string | null>(null);

  const load = useCallback(
    async (cursor?: string) => {
      try {
        const page = unwrap(await api.GET("/ads/campaigns", { params: { query: { status: "in_review", limit: PAGE, cursor } } }));
        setItems((cur) => (cursor ? [...(cur ?? []), ...page.items] : page.items));
        setNext(page.next_cursor);
        setError(null);
      } catch (e) {
        setError(message(e));
      }
    },
    [api],
  );
  useEffect(() => {
    void load();
  }, [load]);

  function decided(c: Campaign) {
    setItems((cur) => cur?.filter((x) => x.id !== c.id) ?? null);
    setDone(`${c.name}: ${c.status === "approved" ? "approved" : "rejected"}.`);
    void refresh();
  }

  return (
    <AdsShell>
      {error ? <OpsNotice>Could not load the review queue: {error}</OpsNotice> : null}
      {done ? <OpsNotice tone="ok">{done}</OpsNotice> : null}
      <section aria-labelledby="review-h">
        <h2 id="review-h" className="bp-sr">
          Creative review
        </h2>
        {items === null ? <p className="op-empty">Loading…</p> : null}
        {items?.length === 0 ? (
          <div className="op-card bp-blank">
            <Icon name="task_alt" size={32} />
            <p className="op-mu">No creatives waiting for review.</p>
          </div>
        ) : null}
        <ul className="bp-cards">
          {items?.map((c) => (
            <li key={c.id}>
              <CreativeCard campaign={c} onDecided={decided} />
            </li>
          ))}
        </ul>
        {next ? (
          <button type="button" className="op-btn bp-more" onClick={() => void load(next)}>
            Load more
          </button>
        ) : null}
      </section>
    </AdsShell>
  );
}

function CreativeCard({ campaign: c, onDecided }: { campaign: Campaign; onDecided: (c: Campaign) => void }) {
  const api = useApi();
  const { advertisers } = useAdsData();
  const adv = advertisers.get(c.advertiser_id);
  const [video, setVideo] = useState<Schemas["Video"] | null>(null);
  const [rejecting, setRejecting] = useState(false);
  const [reason, setReason] = useState<Reason | "">("");
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api
      .GET("/videos/{video_id}", { params: { path: { video_id: c.video_id } } })
      .then((r) => setVideo(unwrap(r)))
      .catch(() => setVideo(null));
  }, [api, c.video_id]);

  async function decide(decision: "approve" | "reject") {
    setBusy(true);
    setError(null);
    try {
      const body = decision === "reject" ? { decision, reason: reason as Reason, note: note.trim() || undefined } : { decision };
      const out = unwrap(
        await api.POST("/ads/campaigns/{campaign_id}/review", {
          params: { path: { campaign_id: c.id }, header: { "Idempotency-Key": idempotencyKey() } },
          body,
        }),
      );
      onDecided(out);
    } catch (e) {
      setError(message(e));
      setBusy(false);
    }
  }

  const verified = adv?.kyb_status === "verified";
  const restricted = adv ? RESTRICTED.includes(adv.category) : false;
  const title = adv?.name ?? "Unknown advertiser";
  return (
    <article className="op-card bp-card" aria-label={`Creative: ${c.name}`}>
      <div className="bp-creative">
        {video?.playback ? (
          <Player playback={video.playback} label={`Ad creative for ${c.name}`} />
        ) : (
          <div className="bp-player bp-player-empty">{video ? "The video is not playable yet." : "Loading creative…"}</div>
        )}
        <span className="bp-fmt">{FORMAT_LABEL[c.format]}</span>
      </div>
      <div className="bp-card-body">
        <strong className="bp-adv">{title}</strong>
        <span className="op-mu bp-line">
          {adv ? CATEGORY_LABEL[adv.category] : "—"} · {countriesLabel(c.countries)} · {formatMoney(c.budget.minor_units, c.budget.currency)}
        </span>
        <span className="bp-name">{c.name}</span>
        <span className="op-mono op-mu bp-line">
          {day(c.starts_on)} – {day(c.ends_on)} · {c.min_age}+ · sent {age(c.created_at)}
        </span>
        <span className="op-mono bp-url" title={c.landing_url}>
          {c.landing_url}
        </span>
        {video?.caption ? <p className="bp-caption">“{video.caption}”</p> : null}
        <span className="op-row bp-flags">
          {!verified ? (
            <span className="op-pill" data-tone="warn">
              {adv ? KYB_LABEL[adv.kyb_status] : "KYB unknown"}
            </span>
          ) : null}
          {restricted ? (
            <span className="op-pill" data-tone="warn">
              Restricted category
            </span>
          ) : null}
        </span>
        {error ? <p className="op-err">{error}</p> : null}
        {rejecting ? (
          <div className="bp-reject">
            <label className="op-field">
              Reason
              <select className="op-input" value={reason} onChange={(e) => setReason(e.target.value as Reason)}>
                <option value="">Choose a reason…</option>
                {(Object.keys(REASON_LABEL) as Reason[]).map((r) => (
                  <option key={r} value={r}>
                    {REASON_LABEL[r]}
                  </option>
                ))}
              </select>
            </label>
            <label className="op-field">
              Note for the advertiser <small>optional</small>
              <input className="op-input" value={note} maxLength={500} onChange={(e) => setNote(e.target.value)} />
            </label>
            <div className="op-row bp-actions">
              <button type="button" className="op-btn" data-variant="ink" disabled={!reason || busy} onClick={() => void decide("reject")}>
                Confirm reject
              </button>
              <button type="button" className="op-btn" disabled={busy} onClick={() => setRejecting(false)}>
                Cancel
              </button>
            </div>
          </div>
        ) : (
          <div className="op-row bp-actions">
            <button type="button" className="op-btn" data-variant="ink" disabled={!verified || busy} onClick={() => void decide("approve")}>
              Approve
            </button>
            <button type="button" className="op-btn" disabled={busy} onClick={() => setRejecting(true)}>
              Reject
            </button>
          </div>
        )}
        {!verified && adv ? (
          <OpsLink to="/advertisers?kyb=pending" className="op-mono bp-hint">
            Verify the advertiser to approve
          </OpsLink>
        ) : null}
      </div>
    </article>
  );
}
