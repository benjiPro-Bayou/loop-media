"use client";
import { unwrap, type Schemas, type Video } from "@loop/api-client";
import { Button, formatCount, Icon, ProblemNotice, Toggle } from "@loop/ui";
import { useEffect, useState } from "react";
import { useApi } from "@/lib/api";
import { followLabel, loadProfile, setFollow, type Follow } from "@/lib/people";
import { ReportForm } from "./ReportForm";

// What you can do with a video or its creator (ADR 0062): like, save, repost
// and send to a chat (ADR 0067), and follow from anywhere; report others' videos; edit and delete your own.

/** Like, save and repost, with their counts. A tap shows at once and is taken back if the server refuses. */
export function LikeSave({ video, comments }: { video: Video; comments?: React.ReactNode }) {
  const { api, me } = useApi();
  const [stats, setStats] = useState<Schemas["VideoStats"] | null>(null);
  const [error, setError] = useState("");
  const path = { params: { path: { video_id: video.id } } };
  useEffect(() => {
    let live = true;
    setStats(null);
    setError("");
    api
      .GET("/videos/{video_id}/stats", { params: { path: { video_id: video.id } } })
      .then((r) => live && setStats(unwrap(r)))
      .catch(() => undefined);
    return () => {
      live = false;
    };
  }, [api, video.id]);

  async function like() {
    if (!stats) return;
    const on = !stats.liked;
    setStats({ ...stats, liked: on, likes_count: stats.likes_count + (on ? 1 : -1) });
    const r = on ? await api.PUT("/videos/{video_id}/like", path) : await api.DELETE("/videos/{video_id}/like", path);
    if (r.error) refused(stats);
  }
  async function save() {
    if (!stats) return;
    const on = !stats.saved;
    setStats({ ...stats, saved: on, saves_count: stats.saves_count + (on ? 1 : -1) });
    const r = on ? await api.PUT("/videos/{video_id}/save", path) : await api.DELETE("/videos/{video_id}/save", path);
    if (r.error) refused(stats);
  }
  // Only someone else's public video.
  const repostable = !!me && video.creator_id !== me.id && (video.audience ?? "everyone") === "everyone";
  async function repost() {
    if (!stats) return;
    const on = !stats.reposted;
    setStats({ ...stats, reposted: on, reposts_count: (stats.reposts_count ?? 0) + (on ? 1 : -1) });
    const r = on ? await api.PUT("/videos/{video_id}/repost", path) : await api.DELETE("/videos/{video_id}/repost", path);
    if (r.error) refused(stats);
  }
  function refused(old: Schemas["VideoStats"]) {
    setStats(old);
    setError("That didn’t work. Try again.");
  }
  return (
    <>
      <button type="button" className="action" aria-pressed={!!stats?.liked} disabled={!stats} onClick={() => void like()}>
        <span className="action-icon" style={stats?.liked ? { color: "var(--lp-live)" } : {}}>
          <Icon name="favorite" filled />
        </span>
        <span className="sr-only">Like</span> {stats ? formatCount(stats.likes_count) : ""}
      </button>
      {comments}
      <button type="button" className="action" aria-pressed={!!stats?.saved} disabled={!stats} onClick={() => void save()}>
        <span className="action-icon" style={stats?.saved ? { color: "var(--lp-accent)" } : {}}>
          <Icon name="bookmark" filled />
        </span>
        <span className="sr-only">Save</span> {stats ? formatCount(stats.saves_count) : ""}
      </button>
      {repostable ? (
        <button type="button" className="action" aria-pressed={!!stats?.reposted} disabled={!stats} onClick={() => void repost()}>
          <span className="action-icon" style={stats?.reposted ? { color: "var(--lp-accent)" } : {}}>
            <Icon name="repeat" />
          </span>
          <span className="sr-only">Repost</span> {stats ? formatCount(stats.reposts_count ?? 0) : ""}
        </button>
      ) : null}
      {error ? (
        <span role="alert" className="small">
          {error}
        </span>
      ) : null}
    </>
  );
}

/** Follow, Requested or Following; nothing for yourself or someone you blocked. */
export function FollowButton({ id }: { id: string }) {
  const { api, me } = useApi();
  const [state, setState] = useState<Follow | null>(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    let live = true;
    void loadProfile(api, id, true).then((p) => live && setState(p && !p.viewer_blocks ? p : null));
    return () => {
      live = false;
    };
  }, [api, id]);
  if (!state || !me || me.id === id) return null;
  const on = state.viewer_follows || !!state.viewer_requested;
  async function toggle() {
    setBusy(true);
    // Refused (say, they blocked you meanwhile): the button stays as it was.
    await setFollow(api, id, !on).then(setState, () => undefined);
    setBusy(false);
  }
  return (
    <Button variant={on ? "secondary" : "primary"} disabled={busy} onClick={() => void toggle()}>
      {followLabel(state)}
    </Button>
  );
}

/** Report someone else's video. */
export function ReportVideo({ video }: { video: Video }) {
  const [state, setState] = useState<"closed" | "open" | "sent">("closed");
  if (state === "sent") {
    return (
      <p className="small muted" role="status">
        Thanks. Our team will review this video.
      </p>
    );
  }
  if (state === "open") return <ReportForm type="video" id={video.id} onClose={() => setState("closed")} onSent={() => setState("sent")} />;
  return (
    <Button variant="ghost" onClick={() => setState("open")}>
      <Icon name="flag" size={18} /> Report
    </Button>
  );
}

const WHO: [Schemas["VideoAudience"], string][] = [
  ["everyone", "Everyone"],
  ["friends", "Friends"],
  ["only_me", "Only me"],
];

/** Edit or delete your own video. */
export function ManageVideo({ video, onChanged, onDeleted }: { video: Video; onChanged: (v: Video) => void; onDeleted: () => void }) {
  const { api } = useApi();
  const [open, setOpen] = useState<"edit" | "delete" | null>(null);
  const [caption, setCaption] = useState("");
  const [audience, setAudience] = useState<Schemas["VideoAudience"]>("everyone");
  const [comments, setComments] = useState(true);
  const [duet, setDuet] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<Error | null>(null);
  const path = { params: { path: { video_id: video.id } } };

  function show(what: "edit" | "delete" | null) {
    setError(null);
    setCaption(video.caption);
    setAudience(video.audience ?? "everyone");
    setComments(video.allow_comments !== false);
    setDuet(video.allow_duet !== false);
    setOpen(what);
  }
  async function run(fn: () => Promise<void>) {
    setBusy(true);
    setError(null);
    try {
      await fn();
      setOpen(null);
    } catch (e) {
      setError(e as Error);
    } finally {
      setBusy(false);
    }
  }
  const save = () =>
    run(async () => {
      const body = caption.trim();
      // The caption goes along only when it changed: it is checked again.
      onChanged(unwrap(await api.PATCH("/videos/{video_id}", { ...path, body: { ...(body !== video.caption ? { caption: body } : {}), audience, allow_comments: comments, allow_duet: duet } })));
    });
  const remove = () =>
    run(async () => {
      unwrap(await api.DELETE("/videos/{video_id}", path));
      onDeleted();
    });

  if (open === "edit") {
    return (
      <form
        className="sc-form creator-card"
        aria-label="Edit post"
        onSubmit={(e) => {
          e.preventDefault();
          void save();
        }}
      >
        <label>
          Caption
          <textarea value={caption} maxLength={2200} rows={4} autoFocus onChange={(e) => setCaption(e.target.value)} />
        </label>
        <label>
          Who can watch
          <select value={audience} onChange={(e) => setAudience(e.target.value as Schemas["VideoAudience"])}>
            {WHO.map(([v, n]) => (
              <option key={v} value={v}>
                {n}
              </option>
            ))}
          </select>
        </label>
        <div className="row between">
          Allow comments <Toggle checked={comments} onChange={setComments} label="Allow comments" />
        </div>
        <div className="row between">
          Allow Duet and Stitch <Toggle checked={duet} onChange={setDuet} label="Allow Duet and Stitch" />
        </div>
        {error ? <ProblemNotice title="Not saved" detail={error.message} /> : null}
        <div className="row">
          <Button variant="primary" type="submit" disabled={busy}>
            Save
          </Button>
          <Button variant="ghost" onClick={() => show(null)}>
            Cancel
          </Button>
        </div>
      </form>
    );
  }
  if (open === "delete") {
    return (
      <div className="comment-menu" role="alertdialog" aria-label="Delete this video?">
        <p className="small">Delete this video? It disappears for everyone right away, with its comments and likes. You can’t undo this.</p>
        <Button variant="primary" disabled={busy} onClick={() => void remove()}>
          Delete video
        </Button>
        <Button variant="ghost" onClick={() => show(null)}>
          Keep it
        </Button>
        {error ? <ProblemNotice title="Not deleted" detail={error.message} /> : null}
      </div>
    );
  }
  return (
    <>
      <Button onClick={() => show("edit")}>
        <Icon name="edit" size={18} /> Edit
      </Button>
      <Button onClick={() => show("delete")}>
        <Icon name="delete" size={18} /> Delete
      </Button>
    </>
  );
}
