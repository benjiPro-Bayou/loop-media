"use client";
import { unwrap, type Schemas } from "@loop/api-client";
import { Avatar, formatCount, Icon, onTabListKeyDown, ProblemNotice } from "@loop/ui";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import { AppShell } from "@/components/AppShell";
import { VideoGrid } from "@/components/Tiles";
import { useApi } from "@/lib/api";
import { useHandle } from "@/lib/people";

// Search results (phone screen 08 on the web): Top, Videos, Users, Sounds
// and LIVE, from /search/* (OpenSearch for users and videos).
const TABS = ["Top", "Videos", "Users", "Sounds", "LIVE"] as const;
type Tab = (typeof TABS)[number];

interface Results {
  videos: Schemas["Video"][];
  users: Schemas["User"][];
  sounds: Schemas["Sound"][];
  live: Schemas["LiveStream"][];
}

function SoundItem({ s }: { s: Schemas["Sound"] }) {
  const owner = useHandle(s.owner_id);
  return (
    <li className="person">
      <span className="action-icon" aria-hidden>
        <Icon name="music_note" />
      </span>
      <div className="grow">
        <Link href={`/v/${s.source_video_id}`}>
          <strong>{s.title}</strong>
        </Link>
        <div className="muted small">
          {owner} · {formatCount(s.video_count)} videos · {Math.round(s.duration_ms / 1000)} s
        </div>
      </div>
    </li>
  );
}

function LiveItem({ s }: { s: Schemas["LiveStream"] }) {
  const host = useHandle(s.creator_id);
  return (
    <li className="person">
      <span className="live-badge">LIVE</span>
      <div className="grow">
        <Link href={`/live/${s.id}`}>
          <strong>{s.title}</strong>
        </Link>
        <div className="muted small">
          {host} · {formatCount(s.viewers)} watching
        </div>
      </div>
    </li>
  );
}

function Users({ users }: { users: Schemas["User"][] }) {
  return (
    <ul className="people">
      {users.map((u) => (
        <li key={u.id} className="person">
          <Avatar name={u.display_name || u.handle} src={u.photo_url} size={44} />
          <div className="grow">
            <Link href={`/u/${u.id}`}>
              <strong>{u.display_name}</strong>
            </Link>
            <div className="muted small">@{u.handle}</div>
          </div>
        </li>
      ))}
    </ul>
  );
}

function SearchResults() {
  const { api } = useApi();
  const q = (useSearchParams().get("q") ?? "").trim();
  const [tab, setTab] = useState<Tab>("Top");
  const [res, setRes] = useState<Results | null>(null);
  const [error, setError] = useState<Error | null>(null);
  useEffect(() => {
    if (!q) return;
    let live = true;
    setRes(null);
    setError(null);
    const query = { q, limit: 30 };
    Promise.all([
      api.GET("/search/videos", { params: { query } }).then(unwrap),
      api.GET("/search/users", { params: { query } }).then(unwrap),
      api.GET("/search/sounds", { params: { query } }).then(unwrap),
      api.GET("/search/live", { params: { query } }).then(unwrap),
    ])
      .then(([v, u, s, l]) => live && setRes({ videos: v.items, users: u.items, sounds: s.items, live: l.items }))
      .catch((e: Error) => live && setError(e));
    return () => {
      live = false;
    };
  }, [api, q]);

  if (!q) {
    return (
      <div className="page">
        <h1 className="page-h1">Search Loop</h1>
        <p className="muted">Find videos, creators, sounds and hashtags with the search box at the top.</p>
      </div>
    );
  }
  return (
    <div className="page">
      <h1 className="page-h1">Results for “{q}”</h1>
      <div className="tabs" role="tablist" aria-label="Result types" onKeyDown={onTabListKeyDown}>
        {TABS.map((t) => (
          <button key={t} type="button" role="tab" className="tab" aria-selected={tab === t} tabIndex={tab === t ? 0 : -1} onClick={() => setTab(t)}>
            {t}
          </button>
        ))}
      </div>
      {error ? <ProblemNotice title="Search failed" detail={error.message} /> : null}
      {!res && !error ? <p className="muted">Searching…</p> : null}
      {res ? (
        <div role="tabpanel" aria-label={tab}>
          {tab === "Top" ? (
            <>
              {res.users.length ? <Users users={res.users.slice(0, 3)} /> : null}
              <VideoGrid videos={res.videos} empty={res.users.length ? undefined : `Nothing found for “${q}”.`} />
            </>
          ) : null}
          {tab === "Videos" ? <VideoGrid videos={res.videos} empty={`No videos for “${q}”.`} /> : null}
          {tab === "Users" ? res.users.length ? <Users users={res.users} /> : <p className="muted">No people for “{q}”.</p> : null}
          {tab === "Sounds" ? (
            res.sounds.length ? (
              <ul className="people">
                {res.sounds.map((s) => (
                  <SoundItem key={s.id} s={s} />
                ))}
              </ul>
            ) : (
              <p className="muted">No sounds for “{q}”.</p>
            )
          ) : null}
          {tab === "LIVE" ? (
            res.live.length ? (
              <ul className="people">
                {res.live.map((s) => (
                  <LiveItem key={s.id} s={s} />
                ))}
              </ul>
            ) : (
              <p className="muted">No one is LIVE for this search.</p>
            )
          ) : null}
        </div>
      ) : null}
    </div>
  );
}

export default function SearchPage() {
  return (
    <AppShell>
      <Suspense fallback={null}>
        <SearchResults />
      </Suspense>
    </AppShell>
  );
}
