"use client";
import { unwrap, type LoopClient, type Schemas } from "@loop/api-client";
import { Avatar, Button, formatCount, Icon, onTabListKeyDown, ProblemNotice } from "@loop/ui";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { AppShell } from "@/components/AppShell";
import { listQuery, savedVideos, VideoPages } from "@/components/People";
import { ReportForm } from "@/components/ReportForm";
import { VideoGrid } from "@/components/Tiles";
import { useApi } from "@/lib/api";
import { followLabel, loadProfile, setFollow } from "@/lib/people";

// Profile (phone screens 09/10 on the web): name, handle, counts, bio and
// link, Follow/Message, the video grid, playlists, liked and saved videos,
// and reporting or blocking the account (ADR 0062). Your own profile
// edits name, bio and link (PATCH /users/me) and links to Settings and
// Coins. Private accounts show their videos to followers only (ADR 0042).
type Profile = Schemas["UserProfile"];
const TABS = ["Videos", "Playlists", "Liked", "Saved"] as const; // Saved: your own profile only

function EditProfile({ me, onSaved }: { me: Profile; onSaved: () => void }) {
  const { api } = useApi();
  const [name, setName] = useState(me.display_name);
  const [bio, setBio] = useState(me.bio ?? "");
  const [link, setLink] = useState(me.link ?? "");
  const [error, setError] = useState<Error | null>(null);
  const [busy, setBusy] = useState(false);
  return (
    <form
      className="sc-form"
      onSubmit={(e) => {
        e.preventDefault();
        setBusy(true);
        api
          .PATCH("/users/me", { body: { display_name: name.trim(), bio: bio.trim(), link: link.trim() } })
          .then(unwrap)
          .then(onSaved)
          .catch((err: Error) => setError(err))
          .finally(() => setBusy(false));
      }}
    >
      <label>
        Name
        <input value={name} maxLength={50} onChange={(e) => setName(e.target.value)} required />
      </label>
      <label>
        Bio
        <textarea value={bio} maxLength={80} rows={2} onChange={(e) => setBio(e.target.value)} />
      </label>
      <label>
        Link
        <input value={link} maxLength={200} placeholder="https://" onChange={(e) => setLink(e.target.value)} />
      </label>
      {error ? <ProblemNotice title="Profile not saved" detail={error.message} /> : null}
      <div className="row">
        <Button variant="primary" type="submit" disabled={busy || !name.trim()}>
          Save
        </Button>
      </div>
    </form>
  );
}

export default function ProfilePage() {
  const { id } = useParams<{ id: string }>();
  const { api, me } = useApi();
  const router = useRouter();
  const [p, setP] = useState<Profile | null>(null);
  const [videos, setVideos] = useState<Schemas["Video"][] | null>(null);
  const [lists, setLists] = useState<Schemas["Playlist"][] | null>(null);
  const [tab, setTab] = useState<(typeof TABS)[number]>("Videos");
  const [editing, setEditing] = useState(false);
  const [error, setError] = useState<Error | null>(null);
  const [menu, setMenu] = useState<"menu" | "report" | "block" | null>(null);
  const [note, setNote] = useState("");
  const mine = me?.id === id;

  const load = useCallback(() => {
    loadProfile(api, id, true).then((v) => (v ? setP(v) : setError(new Error("This account does not exist or is not available."))));
    api
      .GET("/users/{user_id}/videos", { params: { path: { user_id: id }, query: { limit: 60 } } })
      .then((r) => setVideos(unwrap(r).items))
      .catch((e: Error) => setError(e));
    api
      .GET("/users/{user_id}/playlists", { params: { path: { user_id: id }, query: { limit: 50 } } })
      .then((r) => setLists(unwrap(r).items))
      .catch(() => setLists([]));
  }, [api, id]);
  useEffect(load, [load]);

  async function follow(on: boolean) {
    if (!p) return;
    try {
      const f = await setFollow(api, id, on);
      setP({ ...p, ...f, followers_count: p.followers_count + Number(f.viewer_follows) - Number(p.viewer_follows) });
      // A private account's videos come and go with the follow.
      if (p.private_account) load();
    } catch (e) {
      setError(e as Error);
    }
  }

  const liked = useCallback(
    async (client: LoopClient, cursor?: string) => unwrap(await client.GET("/users/{user_id}/likes", { params: { path: { user_id: id }, query: listQuery(cursor) } })),
    [id],
  );

  async function block(on: boolean) {
    setMenu(null);
    const path = { params: { path: { user_id: id } } };
    try {
      unwrap(on ? await api.PUT("/users/{user_id}/block", path) : await api.DELETE("/users/{user_id}/block", path));
      load();
    } catch (e) {
      setError(e as Error);
    }
  }

  async function message() {
    try {
      const c = unwrap(
        await api.POST("/conversations", { body: { user_id: id } }),
      );
      router.push(`/messages/${c.id}`);
    } catch (e) {
      setError(e as Error);
    }
  }

  const hidden = p?.private_account && !mine && !p.viewer_follows;
  return (
    <AppShell>
      <div className="page">
        {error ? <ProblemNotice title="Could not load the profile" detail={error.message} /> : null}
        {p ? (
          <>
            <div className="profile-head">
              <Avatar name={p.display_name || p.handle} size={112} />
              <div className="grow">
                <h1>{p.display_name}</h1>
                <div className="muted">
                  @{p.handle} {p.private_account ? <Icon name="lock" size={16} label="Private account" /> : null}
                </div>
                <div className="profile-stats">
                  <Link href={`/u/${id}/people?list=following`}>
                    <b>{formatCount(p.following_count)}</b> <span className="muted">Following</span>
                  </Link>
                  <Link href={`/u/${id}/people?list=followers`}>
                    <b>{formatCount(p.followers_count)}</b> <span className="muted">Followers</span>
                  </Link>
                  <span>
                    <b>{formatCount(p.likes_count)}</b>
                    <span className="muted">Likes</span>
                  </span>
                </div>
                <div className="row">
                  {mine ? (
                    <>
                      <Button onClick={() => setEditing(!editing)}>{editing ? "Close" : "Edit profile"}</Button>
                      <Link href="/settings" className="lp-btn pill-btn">
                        <Icon name="settings" size={18} /> Settings
                      </Link>
                      <Link href="/coins" className="lp-btn pill-btn">
                        <Icon name="toll" size={18} /> Coins
                      </Link>
                    </>
                  ) : p.viewer_blocks ? (
                    <Button variant="primary" onClick={() => void block(false)}>
                      Unblock
                    </Button>
                  ) : (
                    <>
                      <Button variant={p.viewer_follows || p.viewer_requested ? "secondary" : "primary"} onClick={() => void follow(!p.viewer_follows && !p.viewer_requested)}>
                        {followLabel(p)}
                      </Button>
                      <Button onClick={() => void message()}>Message</Button>
                      <Button aria-label="More" aria-expanded={menu === "menu"} onClick={() => setMenu(menu ? null : "menu")}>
                        <Icon name="more_horiz" size={18} />
                      </Button>
                    </>
                  )}
                </div>
              </div>
            </div>
            {menu === "menu" ? (
              <div className="comment-menu">
                <Button onClick={() => setMenu("report")}>Report account</Button>
                <Button onClick={() => setMenu("block")}>Block @{p.handle}</Button>
              </div>
            ) : null}
            {menu === "report" ? (
              <ReportForm
                type="user"
                id={id}
                onClose={() => setMenu(null)}
                onSent={() => {
                  setMenu(null);
                  setNote("Thanks. Our team will review this account.");
                }}
              />
            ) : null}
            {menu === "block" ? (
              <div className="comment-menu" role="alertdialog" aria-label={`Block @${p.handle}?`}>
                <p className="small">
                  They can’t follow you, message you, or see and comment on your videos, and you won’t see theirs. They aren’t told. You can unblock them in Settings, under Privacy.
                </p>
                <Button variant="primary" onClick={() => void block(true)}>
                  Block
                </Button>
                <Button variant="ghost" onClick={() => setMenu(null)}>
                  Cancel
                </Button>
              </div>
            ) : null}
            {note ? (
              <p className="small muted" role="status">
                {note}
              </p>
            ) : null}
            {p.bio ? <p className="profile-bio">{p.bio}</p> : null}
            {p.link ? (
              <a className="profile-link" href={p.link} target="_blank" rel="noopener noreferrer nofollow ugc">
                <Icon name="link" size={16} /> {p.link.replace(/^https:\/\//, "")}
              </a>
            ) : null}
            {mine && editing ? (
              <EditProfile
                me={p}
                onSaved={() => {
                  setEditing(false);
                  load();
                }}
              />
            ) : null}
            <div className="tabs" role="tablist" aria-label="Profile" onKeyDown={onTabListKeyDown}>
              {TABS.filter((t) => mine || t !== "Saved").map((t) => (
                <button key={t} type="button" role="tab" className="tab" aria-selected={tab === t} tabIndex={tab === t ? 0 : -1} onClick={() => setTab(t)}>
                  {t}
                </button>
              ))}
            </div>
            <div role="tabpanel" aria-label={tab}>
              {p.viewer_blocks ? (
                <p className="muted">You blocked this account. Unblock it to see its videos.</p>
              ) : hidden ? (
                <p className="muted">{p.viewer_requested ? "This account is private. You asked to follow it." : "This account is private. Follow it to see its videos."}</p>
              ) : tab === "Videos" ? (
                videos ? (
                  <VideoGrid videos={videos} empty={mine ? "Your videos will show here." : "No videos yet."} />
                ) : (
                  <p className="muted">Loading…</p>
                )
              ) : tab === "Liked" ? (
                <VideoPages key={id} fetchPage={liked} empty={mine ? "Videos you like will show here. Only you see them unless you change that in Settings." : "Their liked videos are private, or there are none yet."} />
              ) : tab === "Saved" ? (
                <VideoPages fetchPage={savedVideos} empty="Videos you save will show here. Only you can see them." />
              ) : lists && lists.length ? (
                <ul className="people">
                  {lists.map((l) => (
                    <li key={l.id} className="person">
                      <span className="action-icon" aria-hidden>
                        <Icon name="playlist_play" />
                      </span>
                      <div className="grow">
                        <strong>{l.name}</strong>
                        <div className="muted small">{formatCount(l.video_count)} videos</div>
                      </div>
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="muted">No playlists yet.</p>
              )}
            </div>
          </>
        ) : !error ? (
          <p className="muted">Loading…</p>
        ) : null}
      </div>
    </AppShell>
  );
}
