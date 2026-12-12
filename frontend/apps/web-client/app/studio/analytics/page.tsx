"use client";
import { unwrap, type Schemas } from "@loop/api-client";
import { Icon, onTabListKeyDown, ProblemNotice } from "@loop/ui";
import Link from "next/link";
import { useEffect, useState } from "react";
import { AppShell } from "@/components/AppShell";
import { useApi } from "@/lib/api";
import { change, compact, watchTime } from "@/lib/analytics";

// WG7 Studio analytics (ADR 0021): period picker, Overview (figures against
// the period before, daily views, traffic sources, top posts), Content,
// Followers, LIVE and Earnings (LIVE gifts, ADR 0035). The design's Viewers
// tab (audience age, locations) is left out: demographics are not
// collected (OQ-AN2).
type Overview = Schemas["CreatorAnalytics"];
type LiveStream = Schemas["LiveStream"];
const TABS = ["Overview", "Content", "Followers", "LIVE", "Earnings"] as const;
type Tab = (typeof TABS)[number];
const RANGES = [7, 28, 60] as const;
const SOURCE_LABEL: Record<Overview["sources"][number]["source"], string> = {
  feed: "For You feed",
  profile: "Profile",
  search: "Search",
  link: "Shared link",
  other: "Other",
};

export default function StudioAnalyticsPage() {
  const { api, me } = useApi();
  const [tab, setTab] = useState<Tab>("Overview");
  const [days, setDays] = useState<(typeof RANGES)[number]>(28);
  const [data, setData] = useState<Overview | null>(null);
  const [error, setError] = useState<Error | null>(null);

  useEffect(() => {
    if (!me) return;
    let live = true;
    api
      .GET("/analytics/overview", { params: { query: { days } } })
      .then((r) => live && (setData(unwrap(r)), setError(null)))
      .catch((e: Error) => live && setError(e));
    return () => {
      live = false;
    };
  }, [api, me, days]);

  return (
    <AppShell studio>
      <div className="an-page">
        <div className="an-head">
          <h1 className="live-h1">Analytics</h1>
          <label className="an-range">
            <span className="sr-only">Date range</span>
            <select value={days} onChange={(e) => setDays(Number(e.target.value) as (typeof RANGES)[number])}>
              {RANGES.map((d) => (
                <option key={d} value={d}>
                  Last {d} days
                </option>
              ))}
            </select>
            <Icon name="expand_more" size={18} />
          </label>
        </div>
        <div className="an-tabs" role="tablist" onKeyDown={onTabListKeyDown} aria-label="Analytics sections">
          {TABS.map((t) => (
            <button key={t} type="button" role="tab" aria-selected={t === tab} tabIndex={t === tab ? 0 : -1} className="an-tab" onClick={() => setTab(t)}>
              {t}
            </button>
          ))}
        </div>
        {error ? <ProblemNotice title="Could not load analytics" detail={error.message} /> : null}
        <div role="tabpanel" aria-label={tab}>
          {tab === "Earnings" ? <EarningsTab /> : tab === "LIVE" ? <LiveTab /> : !data ? null : tab === "Overview" ? <OverviewTab data={data} /> : tab === "Content" ? <ContentTab data={data} /> : <FollowersTab data={data} />}
        </div>
        <p className="an-note">Days are in UTC. A view counts once per person per video every 30 minutes; your own views, likes and comments are not counted.</p>
      </div>
    </AppShell>
  );
}

function Kpi({ name, value, previous }: { name: string; value: number; previous: number }) {
  const c = change(value, previous);
  return (
    <div className="an-kpi">
      <span className="an-kpi-n">{name}</span>
      <strong className="an-kpi-v">{compact(value)}</strong>
      <span className={`an-kpi-d${c ? (c.up ? " up" : " down") : ""}`}>{c ? (c.text === "new" ? "New this period" : `${c.text} vs previous period`) : "No change"}</span>
    </div>
  );
}

function Bars({ title, values, labels }: { title: string; values: number[]; labels: string[] }) {
  const max = Math.max(1, ...values);
  const total = values.reduce((a, b) => a + b, 0);
  return (
    <figure className="an-card an-chart">
      <figcaption className="an-card-h">{title}</figcaption>
      <div className="an-bars" role="img" aria-label={`${title}: ${total} in total, highest ${max} on one day`}>
        {values.map((v, i) => (
          <span key={labels[i]} className="an-bar" style={{ height: `${Math.max(2, (v / max) * 100)}%` }} title={`${labels[i]}: ${v}`} />
        ))}
      </div>
      <div className="an-axis" aria-hidden="true">
        <span>{labels[0]}</span>
        <span>{labels[labels.length - 1]}</span>
      </div>
    </figure>
  );
}

const shortDate = (d: string) => new Date(`${d}T00:00:00Z`).toLocaleDateString(undefined, { month: "short", day: "numeric", timeZone: "UTC" });

function OverviewTab({ data }: { data: Overview }) {
  const sources = [...data.sources].sort((a, b) => b.views - a.views);
  const total = sources.reduce((a, s) => a + s.views, 0);
  return (
    <>
      <div className="an-kpis">
        <Kpi name="Video views" {...data.video_views} />
        <Kpi name="Profile views" {...data.profile_views} />
        <Kpi name="Likes" {...data.likes} />
        <Kpi name="Comments" {...data.comments} />
        <Kpi name="New followers" {...data.new_followers} />
      </div>
      <div className="an-row">
        <Bars title="Video views · daily" values={data.daily.map((d) => d.views)} labels={data.daily.map((d) => shortDate(d.date))} />
        <section className="an-card">
          <h2 className="an-card-h">Traffic sources</h2>
          {total === 0 ? <p className="muted">No views yet in this period.</p> : null}
          <ul className="an-list">
            {sources.map((s) => (
              <li key={s.source}>
                <div className="an-src">
                  <span>{SOURCE_LABEL[s.source]}</span>
                  <span className="mono">{total ? `${((s.views / total) * 100).toFixed(1)}%` : "0%"}</span>
                </div>
                <div className="an-meter" aria-hidden="true">
                  <span style={{ width: `${total ? (s.views / total) * 100 : 0}%` }} />
                </div>
              </li>
            ))}
          </ul>
        </section>
      </div>
      <TopPosts data={data} limit={5} />
    </>
  );
}

function TopPosts({ data, limit }: { data: Overview; limit?: number }) {
  const rows = limit ? data.top_videos.slice(0, limit) : data.top_videos;
  return (
    <section className="an-card">
      <h2 className="an-card-h">Top posts</h2>
      {rows.length === 0 ? <p className="muted">Your most viewed videos in this period show up here.</p> : null}
      <ol className="an-list">
        {rows.map((v) => (
          <li key={v.video_id} className="an-post">
            <span className="an-thumb" aria-hidden="true" />
            <div>
              <Link href={`/v/${v.video_id}`}>
                <Caption id={v.video_id} />
              </Link>
              <p className="muted">
                {compact(v.views)} views · {watchTime(v.avg_watch_ms)} avg watch
              </p>
            </div>
          </li>
        ))}
      </ol>
    </section>
  );
}

function Caption({ id }: { id: string }) {
  const { api } = useApi();
  const [text, setText] = useState<string | null>(null);
  useEffect(() => {
    api
      .GET("/videos/{video_id}", { params: { path: { video_id: id } } })
      .then((r) => setText(unwrap(r).caption || "Untitled video"))
      .catch(() => setText("Video"));
  }, [api, id]);
  return <strong>{text ?? "…"}</strong>;
}

function ContentTab({ data }: { data: Overview }) {
  return (
    <>
      <div className="an-kpis">
        <Kpi name="Video views" {...data.video_views} />
        <div className="an-kpi">
          <span className="an-kpi-n">Average watch time</span>
          <strong className="an-kpi-v">{watchTime(data.avg_watch_ms)}</strong>
          <span className="an-kpi-d">per view</span>
        </div>
      </div>
      <TopPosts data={data} />
    </>
  );
}

function FollowersTab({ data }: { data: Overview }) {
  return (
    <>
      <div className="an-kpis">
        <Kpi name="New followers" {...data.new_followers} />
        <Kpi name="Profile views" {...data.profile_views} />
      </div>
      <Bars title="New followers · daily" values={data.daily.map((d) => d.follows)} labels={data.daily.map((d) => shortDate(d.date))} />
    </>
  );
}

function LiveTab() {
  const { api } = useApi();
  const [items, setItems] = useState<LiveStream[] | null>(null);
  const [error, setError] = useState<Error | null>(null);
  useEffect(() => {
    api
      .GET("/live/streams/mine")
      .then((r) => setItems(unwrap(r).items))
      .catch((e: Error) => setError(e));
  }, [api]);
  if (error) return <ProblemNotice title="Could not load your LIVE streams" detail={error.message} />;
  if (!items) return null;
  if (items.length === 0) return <p className="muted">Your LIVE streams, with peak viewers, show up here.</p>;
  return (
    <section className="an-card">
      <h2 className="an-card-h">Your LIVE streams</h2>
      <table className="an-table">
        <thead>
          <tr>
            <th scope="col">Title</th>
            <th scope="col">Started</th>
            <th scope="col">Duration</th>
            <th scope="col">Peak viewers</th>
          </tr>
        </thead>
        <tbody>
          {items.map((s) => {
            const mins = s.started_at && s.ended_at ? Math.round((new Date(s.ended_at).getTime() - new Date(s.started_at).getTime()) / 60000) : null;
            return (
              <tr key={s.id}>
                <td>{s.status === "live" ? <Link href={`/live/${s.id}`}>{s.title}</Link> : s.title}</td>
                <td>{s.started_at ? new Date(s.started_at).toLocaleString() : "Not started"}</td>
                <td>{s.status === "live" ? "On air" : mins !== null ? `${mins} min` : "—"}</td>
                <td className="mono">{compact(s.peak_viewers)}</td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </section>
  );
}

const usd = (minor: number) => `$${Math.floor(minor / 100).toLocaleString("en")}.${String(minor % 100).padStart(2, "0")}`;

// Gift earnings (ADR 0035): 1 coin = 1 diamond = $0.005, held 7 days, then
// added to the payee balance that Loop's finance team pays out.
function EarningsTab() {
  const { api } = useApi();
  const [e, setE] = useState<Schemas["GiftEarnings"] | null>(null);
  const [gifts, setGifts] = useState<Schemas["GiftReceived"][]>([]);
  const [names, setNames] = useState<Record<string, string>>({});
  const [error, setError] = useState<Error | null>(null);
  useEffect(() => {
    let live = true;
    Promise.all([api.GET("/coins/earnings"), api.GET("/coins/earnings/gifts", { params: { query: { limit: 20 } } }), api.GET("/coins/gifts")])
      .then(([a, b, c]) => {
        if (!live) return;
        setE(unwrap(a));
        setGifts(unwrap(b).items);
        setNames(Object.fromEntries(unwrap(c).items.map((g) => [g.id, g.name])));
      })
      .catch((err: Error) => live && setError(err));
    return () => {
      live = false;
    };
  }, [api]);
  if (error) return <ProblemNotice title="Could not load earnings" detail={error.message} />;
  if (!e) return null;
  return (
    <>
      <div className="an-kpis">
        <div className="an-kpi">
          <span className="an-kpi-n">Diamonds</span>
          <strong className="an-kpi-v">{compact(e.diamonds)}</strong>
          <span className="an-kpi-d">{compact(e.gifts)} gifts received</span>
        </div>
        <div className="an-kpi">
          <span className="an-kpi-n">On hold</span>
          <strong className="an-kpi-v">{usd(e.on_hold)}</strong>
          <span className="an-kpi-d">released after 7 days</span>
        </div>
        <div className="an-kpi">
          <span className="an-kpi-n">Ready for payout</span>
          <strong className="an-kpi-v">{usd(e.available)}</strong>
          <span className="an-kpi-d">paid by Loop finance</span>
        </div>
        <div className="an-kpi">
          <span className="an-kpi-n">Released, all time</span>
          <strong className="an-kpi-v">{usd(e.released)}</strong>
          <span className="an-kpi-d">{e.currency}</span>
        </div>
      </div>
      <section className="an-card">
        <h2 className="an-card-h">Recent gifts</h2>
        {gifts.length === 0 ? <p className="muted">No gifts yet. Viewers send gifts during your LIVE streams.</p> : null}
        <ul className="an-list">
          {gifts.map((g) => (
            <li key={g.id}>
              <div className="an-src">
                <span>
                  {names[g.gift_id] ?? "Gift"}
                  {g.count > 1 ? ` x${g.count}` : ""}
                </span>
                <span className="mono">
                  {g.coins.toLocaleString("en")} diamonds · {new Date(g.created_at).toLocaleDateString(undefined, { month: "short", day: "numeric" })}
                </span>
              </div>
            </li>
          ))}
        </ul>
      </section>
      <p className="an-note">1 diamond is worth $0.005: half of what viewers pay for coins after app store and payment fees.</p>
    </>
  );
}
