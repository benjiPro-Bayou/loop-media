"use client";
import { unwrap, type LoopClient, type Schemas } from "@loop/api-client";
import { Avatar, Button, formatCount, Icon, onTabListKeyDown, ProblemNotice } from "@loop/ui";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";
import { AppShell } from "@/components/AppShell";
import { listQuery, savedVideos, SuggestedAccounts, VideoPages } from "@/components/People";
import { FollowButton } from "@/components/VideoActions";
import { ReportForm } from "@/components/ReportForm";
import { VideoGrid } from "@/components/Tiles";
import { useApi } from "@/lib/api";
import { squarePhoto } from "@/lib/photo";
import { followLabel, loadProfile, setFollow } from "@/lib/people";

// Profile (phone screens 09/10 on the web): name, handle, counts, bio and
// link, Follow/Message, the video grid, playlists, liked and saved videos,
// and reporting or blocking the account (ADR 0062). Your own profile
// edits photo, username, name, bio and link (ADR 0064) and links to Settings and
// Coins. Private accounts show their videos to followers only (ADR 0042).
type Profile = Schemas["UserProfile"];
const TABS = ["Videos", "Reposts", "Playlists", "Liked", "Saved"] as const; // Saved: your own profile only

function EditProfile({ me, onSaved }: { me: Profile; onSaved: () => void }) {
  const { api, setMe } = useApi();
  const [handle, setHandle] = useState(me.handle);
  const [photo, setPhoto] = useState(me.photo_url);
  const file = useRef<HTMLInputElement>(null);
  const [name, setName] = useState(me.display_name);
  const [bio, setBio] = useState(me.bio ?? "");
  const [link, setLink] = useState(me.link ?? "");
  const [error, setError] = useState<Error | null>(null);
  const [busy, setBusy] = useState(false);
  const newHandle = handle.trim().replace(/^@/, "").toLowerCase();
  // The photo is saved at once; the rest with Save.
  async function changePhoto(f: File | null) {
    setBusy(true);
    setError(null);
    try {
      if (f) {
        const u = unwrap(
          await api.PUT("/users/me/photo", {
            body: (await squarePhoto(f)) as unknown as string,
            bodySerializer: (b: unknown) => b as BodyInit,
            headers: { "Content-Type": "image/jpeg" },
          }),
        );
        setPhoto(u.photo_url);
      } else {
        unwrap(await api.DELETE("/users/me/photo"));
        setPhoto(undefined);
      }
      setMe(unwrap(await api.GET("/users/me")));
    } catch (e) {
      setError(e as Error);
    } finally {
      setBusy(false);
      if (file.current) file.current.value = "";
    }
  }
  return (
    <form
      className="sc-form"
      onSubmit={(e) => {
        e.preventDefault();
        setBusy(true);
        setError(null);
        api
          .PATCH("/users/me", { body: { ...(newHandle !== me.handle ? { handle: newHandle } : {}), display_name: name.trim(), bio: bio.trim(), link: link.trim() } })
          .then(unwrap)
          .then((u) => {
            setMe(u);
            onSaved();
          })
          .catch((err: Error) => setError(err))
          .finally(() => setBusy(false));
      }}
    >
      <div className="row">
        <Avatar name={me.display_name || me.handle} src={photo} size={72} />
        <input ref={file} type="file" accept="image/jpeg,image/png,image/webp" hidden aria-label="Photo file" onChange={(e) => e.target.files?.[0] && void changePhoto(e.target.files[0])} />
        <Button disabled={busy} onClick={() => file.current?.click()}>
          {photo ? "Change photo" : "Add photo"}
        </Button>
        {photo ? (
          <Button variant="ghost" disabled={busy} onClick={() => void changePhoto(null)}>
            Remove photo
          </Button>
        ) : null}
      </div>
      <label>
        Username
        <input value={handle} minLength={3} maxLength={30} autoCapitalize="none" spellCheck={false} onChange={(e) => setHandle(e.target.value)} required />
        <span className="muted small">You can change it once every 30 days. You still log in the same way as before.</span>
      </label>
      <label>
        Name
        <input value={name} maxLength={30} onChange={(e) => setName(e.target.value)} required />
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
  const [similar, setSimilar] = useState(false);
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
      setP({ ...p, ...f, viewer_notified: f.viewer_follows && !!p.viewer_notified, followers_count: p.followers_count + Number(f.viewer_follows) - Number(p.viewer_follows) });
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

  const reposted = useCallback(
    async (client: LoopClient, cursor?: string) => unwrap(await client.GET("/users/{user_id}/reposts", { params: { path: { user_id: id }, query: listQuery(cursor) } })),
    [id],
  );

  /** The bell: hear about their new videos (ADR 0067). */
  async function notify(on: boolean) {
    if (!p) return;
    const path = { params: { path: { user_id: id } } };
    try {
      unwrap(on ? await api.PUT("/users/{user_id}/post-notifications", path) : await api.DELETE("/users/{user_id}/post-notifications", path));
      setP({ ...p, viewer_notified: on });
      setNote(on ? `You’ll hear about @${p.handle}’s new videos in your inbox.` : "");
    } catch (e) {
      setError(e as Error);
    }
  }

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
              <Avatar name={p.display_name || p.handle} src={p.photo_url} size={112} />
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
                      {p.viewer_follows ? (
                        <Button aria-label="Post notifications" aria-pressed={!!p.viewer_notified} onClick={() => void notify(!p.viewer_notified)}>
                          <Icon name={p.viewer_notified ? "notifications_active" : "notifications"} size={18} />
                        </Button>
                      ) : null}
                      <Button aria-label="Suggested accounts" aria-expanded={similar} onClick={() => setSimilar(!similar)}>
                        <Icon name={similar ? "expand_less" : "expand_more"} size={18} />
                      </Button>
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
            {similar && !mine && !p.viewer_blocks ? <SuggestedAccounts key={id} id={id} action={(u) => <FollowButton id={u.id} />} /> : null}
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
              ) : tab === "Reposts" ? (
                <VideoPages key={`reposts-${id}`} fetchPage={reposted} empty={mine ? "Videos you repost will show here." : "No reposts yet."} />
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
