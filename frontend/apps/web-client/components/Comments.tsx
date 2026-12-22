"use client";
import { idempotencyKey, unwrap, type Comment, type Schemas, type Video } from "@loop/api-client";
import { Avatar, Button, formatCount, Icon, ProblemNotice, timeAgo } from "@loop/ui";
import Link from "next/link";
import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { useApi } from "@/lib/api";
import { useProfile } from "@/lib/people";
import { REPORT_REASONS } from "@/lib/reports";

// Comments on a video (ADR 0059): like, reply, edit and delete your own,
// report others'. The video's creator can also delete, pin, and send a
// gift for a comment (ADR 0060); the best liked one is suggested.
const MAX_COMMENT = 500;
type Sort = "top" | "oldest";
type Open = "menu" | "edit" | "reply" | "delete" | "report" | "gift" | null;

interface Actions {
  video: Video;
  /** Puts a changed comment in the list. */
  changed: (c: Comment) => void;
  removed: (c: Comment) => void;
  replied: (parent: string) => void;
  pinned: (c: Comment, on: boolean) => void;
  reload: () => void;
}

export function Comments({ video }: { video: Video }) {
  const { api, me } = useApi();
  const [sort, setSort] = useState<Sort>("top");
  const [items, setItems] = useState<Comment[]>([]);
  const [cursor, setCursor] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<Error | null>(null);
  const [rewarding, setRewarding] = useState<Comment | null>(null);
  const [dismissed, setDismissed] = useState(false);
  const open = video.state === "published";
  const mine = video.creator_id === me?.id;

  const load = useCallback(
    async (from?: string) => {
      setLoading(true);
      try {
        const page = unwrap(
          await api.GET("/videos/{video_id}/comments", { params: { path: { video_id: video.id }, query: { sort, limit: 20, ...(from ? { cursor: from } : {}) } } }),
        );
        setItems((prev) => (from ? [...prev, ...page.items.filter((c) => !prev.some((p) => p.id === c.id))] : page.items));
        setCursor(page.next_cursor ?? null);
        setError(null);
      } catch (e) {
        setError(e as Error);
      } finally {
        setLoading(false);
      }
    },
    [api, video.id, sort],
  );
  useEffect(() => {
    if (open) void load();
    else setLoading(false);
  }, [open, load]);

  const changed = (c: Comment) => setItems((prev) => prev.map((x) => (x.id === c.id ? c : x)));
  const actions: Actions = {
    video,
    changed,
    removed: (c) => setItems((prev) => prev.filter((x) => x.id !== c.id)),
    replied: (parent) => setItems((prev) => prev.map((x) => (x.id === parent ? { ...x, replies_count: x.replies_count + 1 } : x))),
    pinned: (c, on) =>
      setItems((prev) => {
        const next = prev.map((x) => ({ ...x, pinned: on && x.id === c.id }));
        return on ? [...next.filter((x) => x.pinned), ...next.filter((x) => !x.pinned)] : next;
      }),
    reload: () => void load(),
  };
  // Suggest the best liked comment by someone else that has no gift yet.
  const best =
    mine && !dismissed
      ? items.filter((c) => c.author_id !== video.creator_id && !c.gifts && c.likes_count > 0).sort((a, b) => b.likes_count - a.likes_count || b.replies_count - a.replies_count)[0]
      : undefined;
  const reward = rewarding ?? best;

  return (
    <>
      <div className="panel-tabs comments-head">
        <h2 className="comments-h">Comments</h2>
        <label className="small muted">
          Sort{" "}
          <select aria-label="Sort comments" value={sort} onChange={(e) => setSort(e.target.value as Sort)}>
            <option value="top">Top</option>
            <option value="oldest">Oldest first</option>
          </select>
        </label>
      </div>
      {error ? <ProblemNotice title="Could not load the comments" detail={error.message} /> : null}
      {reward ? (
        <section className="reward" aria-label="Reward your best commenter">
          <Icon name="emoji_events" size={26} style={{ color: "var(--lp-accent)" }} />
          <div className="grow">
            <strong>Reward your best commenter</strong>
            <p className="muted small">
              <Handle id={reward.author_id} />: “{reward.body}”
            </p>
            {rewarding ? (
              <GiftPicker
                comment={rewarding}
                onChanged={(c) => {
                  changed(c);
                }}
                onClose={() => {
                  setRewarding(null);
                }}
              />
            ) : null}
          </div>
          {rewarding ? null : (
            <>
              <Button variant="primary" onClick={() => setRewarding(reward)}>
                Send gift
              </Button>
              <button type="button" className="link-btn muted" aria-label="Not now" onClick={() => setDismissed(true)}>
                <Icon name="close" size={18} />
              </button>
            </>
          )}
        </section>
      ) : null}
      <ul className="comments" aria-label="Comments">
        {!open ? <li className="muted">Comments open when the video is published.</li> : null}
        {open && !loading && !error && items.length === 0 ? <li className="muted">No comments yet. Be the first.</li> : null}
        {items.map((c) => (
          <CommentThread key={c.id} comment={c} actions={actions} />
        ))}
        {loading ? <li className="muted">Loading…</li> : null}
        {cursor && !loading ? (
          <li>
            <Button variant="ghost" onClick={() => void load(cursor)}>
              Load more
            </Button>
          </li>
        ) : null}
      </ul>
      {video.allow_comments === false && !mine ? (
        <p className="muted small comment-input">The creator turned comments off for this video.</p>
      ) : (
        <div className="comment-input">
          <CommentForm
            label="Add comment"
            submit="Post"
            disabled={!open}
            onSubmit={async (body) => {
              const c = unwrap(
                await api.POST("/videos/{video_id}/comments", {
                  params: { path: { video_id: video.id }, header: { "Idempotency-Key": idempotencyKey() } },
                  body: { body },
                }),
              );
              setItems((prev) => [c, ...prev]);
            }}
          />
        </div>
      )}
    </>
  );
}

function Handle({ id }: { id: string }) {
  const p = useProfile(id);
  return (
    <Link href={`/u/${id}`} className="comment-author">
      {p ? `@${p.handle}` : "…"}
    </Link>
  );
}

/** One line of text with its button; clears itself once saved. */
function CommentForm({
  label,
  submit,
  initial = "",
  disabled,
  autoFocus,
  onSubmit,
  onCancel,
}: {
  label: string;
  submit: string;
  initial?: string;
  disabled?: boolean;
  autoFocus?: boolean;
  onSubmit: (body: string) => Promise<void>;
  onCancel?: () => void;
}) {
  const [draft, setDraft] = useState(initial);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<Error | null>(null);
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (autoFocus) input.current?.focus();
  }, [autoFocus]);
  async function save(e: FormEvent) {
    e.preventDefault();
    const body = draft.trim();
    if (!body) return;
    setBusy(true);
    setError(null);
    try {
      await onSubmit(body);
      setDraft("");
    } catch (err) {
      setError(err as Error);
    } finally {
      setBusy(false);
    }
  }
  return (
    <form onSubmit={(e) => void save(e)}>
      {error ? <ProblemNotice title="Comment not saved" detail={error.message} /> : null}
      <div className="row">
        <input
          ref={input}
          className="lp-input lp-field"
          placeholder={`${label}…`}
          aria-label={label}
          maxLength={MAX_COMMENT}
          value={draft}
          disabled={disabled}
          onChange={(e) => setDraft(e.target.value)}
        />
        <button type="submit" className="link-btn" disabled={busy || !draft.trim() || disabled}>
          {submit}
        </button>
        {onCancel ? (
          <button type="button" className="link-btn muted" onClick={onCancel}>
            Cancel
          </button>
        ) : null}
      </div>
    </form>
  );
}

function CommentThread({ comment: c, actions }: { comment: Comment; actions: Actions }) {
  const { api } = useApi();
  const [replies, setReplies] = useState<Comment[] | null>(null);
  const [cursor, setCursor] = useState<string | null>(null);
  const [error, setError] = useState<Error | null>(null);

  const load = useCallback(
    async (from?: string) => {
      try {
        const page = unwrap(await api.GET("/comments/{comment_id}/replies", { params: { path: { comment_id: c.id }, query: { limit: 20, ...(from ? { cursor: from } : {}) } } }));
        setReplies((prev) => (from ? [...(prev ?? []), ...page.items] : page.items));
        setCursor(page.next_cursor ?? null);
        setError(null);
      } catch (e) {
        setError(e as Error);
      }
    },
    [api, c.id],
  );
  const replied = () => {
    actions.replied(c.id);
    void load();
  };
  return (
    <li>
      <CommentItem comment={c} thread={c.id} actions={actions} onReplied={replied} />
      {replies ? (
        <ul className="replies" aria-label="Replies">
          {replies.map((r) => (
            <li key={r.id}>
              <CommentItem
                comment={r}
                thread={c.id}
                onReplied={replied}
                actions={{
                  ...actions,
                  changed: (x) => setReplies((prev) => prev?.map((y) => (y.id === x.id ? x : y)) ?? null),
                  removed: (x) => {
                    setReplies((prev) => prev?.filter((y) => y.id !== x.id) ?? null);
                    actions.changed({ ...c, replies_count: Math.max(0, c.replies_count - 1) });
                  },
                }}
              />
            </li>
          ))}
        </ul>
      ) : null}
      {error ? <ProblemNotice title="Could not load the replies" detail={error.message} /> : null}
      {c.replies_count > 0 ? (
        <button type="button" className="link-btn small replies-more" onClick={() => (replies && !cursor ? setReplies(null) : void load(cursor ?? undefined))}>
          {!replies ? `View ${c.replies_count === 1 ? "1 reply" : `${formatCount(c.replies_count)} replies`}` : cursor ? "View more replies" : "Hide replies"}
        </button>
      ) : null}
    </li>
  );
}

function CommentItem({ comment: c, thread, actions, onReplied }: { comment: Comment; thread: string; actions: Actions; onReplied: () => void }) {
  const { api, me } = useApi();
  const { video } = actions;
  const profile = useProfile(c.author_id);
  const [open, setOpen] = useState<Open>(null);
  const [error, setError] = useState<Error | null>(null);
  const [note, setNote] = useState("");
  const [reason, setReason] = useState<string>(REPORT_REASONS[0]);
  const own = c.author_id === me?.id;
  const mine = video.creator_id === me?.id;
  const canReply = video.allow_comments !== false || mine;
  const handle = profile ? `@${profile.handle}` : "…";
  const path = { params: { path: { comment_id: c.id } } };

  async function run(fn: () => Promise<void>) {
    setError(null);
    try {
      await fn();
      setOpen(null);
    } catch (e) {
      setError(e as Error);
    }
  }
  const like = () =>
    run(async () => {
      unwrap(c.liked ? await api.DELETE("/comments/{comment_id}/like", path) : await api.PUT("/comments/{comment_id}/like", path));
      actions.changed({ ...c, liked: !c.liked, likes_count: c.likes_count + (c.liked ? -1 : 1) });
    });
  const pin = () =>
    run(async () => {
      unwrap(c.pinned ? await api.DELETE("/comments/{comment_id}/pin", path) : await api.PUT("/comments/{comment_id}/pin", path));
      actions.pinned(c, !c.pinned);
    });
  const remove = () =>
    run(async () => {
      unwrap(await api.DELETE("/comments/{comment_id}", path));
      actions.removed(c);
    });
  const block = () =>
    run(async () => {
      unwrap(await api.PUT("/users/{user_id}/block", { params: { path: { user_id: c.author_id } } }));
      actions.reload();
    });
  const report = () =>
    run(async () => {
      unwrap(
        await api.POST("/reports", {
          params: { header: { "Idempotency-Key": idempotencyKey() } },
          body: { target_type: "comment", target_id: c.id, reason },
        }),
      );
      setNote("Thanks. Our team will review this comment.");
    });

  return (
    <div className="comment" role="group" aria-label={`Comment by ${handle}`}>
      <Avatar name={profile?.display_name ?? "?"} size={c.parent_id ? 26 : 36} />
      <div className="comment-main">
        <div className="muted small row comment-names">
          <Handle id={c.author_id} />
          {c.author_id === video.creator_id ? <span className="comment-creator">Creator</span> : null}
          {c.pinned ? (
            <span className="row">
              <Icon name="keep" size={14} /> Pinned
            </span>
          ) : null}
        </div>
        {open === "edit" ? (
          <CommentForm
            label="Edit comment"
            submit="Save"
            initial={c.body}
            autoFocus
            onCancel={() => setOpen(null)}
            onSubmit={async (body) => {
              actions.changed(unwrap(await api.PATCH("/comments/{comment_id}", { ...path, body: { body } })));
              setOpen(null);
            }}
          />
        ) : (
          <div className="comment-body">{c.body}</div>
        )}
        {c.gifts ? (
          <span className="comment-gift">
            <Icon name={c.gifts.icon} size={15} filled style={{ color: "var(--lp-accent)" }} /> {c.gifts.name}
            {c.gifts.count > 1 ? ` +${c.gifts.count - 1}` : ""} from the creator
          </span>
        ) : null}
        <div className="muted small row comment-actions">
          <span>
            {timeAgo(c.created_at)}
            {c.edited_at ? " · Edited" : ""}
          </span>
          <button type="button" className="link-btn row" aria-pressed={c.liked} onClick={() => void like()}>
            <span className="sr-only">
              {c.liked ? "Unlike" : "Like"} {handle}’s comment
            </span>
            <Icon name="favorite" size={16} filled={c.liked} style={c.liked ? { color: "var(--lp-live)" } : {}} /> {c.likes_count ? formatCount(c.likes_count) : ""}
          </button>
          {canReply ? (
            <button type="button" className="link-btn" aria-label={`Reply to ${handle}`} onClick={() => setOpen("reply")}>
              Reply
            </button>
          ) : null}
          <button type="button" className="link-btn" aria-expanded={open === "menu"} aria-label={`More for ${handle}’s comment`} onClick={() => setOpen(open === "menu" ? null : "menu")}>
            <Icon name="more_horiz" size={18} />
          </button>
        </div>
        {open === "menu" ? (
          <div className="comment-menu">
            {mine && !own ? (
              <button type="button" className="lp-btn" onClick={() => setOpen("gift")}>
                Send a gift
              </button>
            ) : null}
            {mine && !c.parent_id ? (
              <button type="button" className="lp-btn" onClick={() => void pin()}>
                {c.pinned ? "Unpin" : "Pin"}
              </button>
            ) : null}
            {own ? (
              <button type="button" className="lp-btn" onClick={() => setOpen("edit")}>
                Edit
              </button>
            ) : null}
            {own || mine ? (
              <button type="button" className="lp-btn" onClick={() => setOpen("delete")}>
                Delete
              </button>
            ) : null}
            {!own ? (
              <>
                <button type="button" className="lp-btn" onClick={() => setOpen("report")}>
                  Report
                </button>
                <button type="button" className="lp-btn" onClick={() => void block()}>
                  Block {handle}
                </button>
              </>
            ) : null}
          </div>
        ) : null}
        {open === "delete" ? (
          <div className="comment-menu" role="alertdialog" aria-label="Delete comment?">
            <p className="small">
              Delete this comment{c.replies_count > 0 && !c.parent_id ? ` and its ${c.replies_count === 1 ? "reply" : `${c.replies_count} replies`}` : ""}? This can’t be undone.
            </p>
            <Button variant="primary" onClick={() => void remove()}>
              Delete comment
            </Button>
            <Button variant="ghost" onClick={() => setOpen(null)}>
              Keep
            </Button>
          </div>
        ) : null}
        {open === "report" ? (
          <div className="comment-menu">
            <label className="small grow">
              Why are you reporting it?
              <select value={reason} onChange={(e) => setReason(e.target.value)}>
                {REPORT_REASONS.map((r) => (
                  <option key={r}>{r}</option>
                ))}
              </select>
            </label>
            <Button variant="primary" onClick={() => void report()}>
              Send report
            </Button>
            <Button variant="ghost" onClick={() => setOpen(null)}>
              Cancel
            </Button>
          </div>
        ) : null}
        {open === "gift" ? <GiftPicker comment={c} onChanged={actions.changed} onClose={() => setOpen(null)} /> : null}
        {open === "reply" ? (
          <CommentForm
            label={`Reply to ${handle}`}
            submit="Reply"
            autoFocus
            onCancel={() => setOpen(null)}
            onSubmit={async (body) => {
              unwrap(
                await api.POST("/videos/{video_id}/comments", {
                  params: { path: { video_id: video.id }, header: { "Idempotency-Key": idempotencyKey() } },
                  body: { body, parent_id: thread },
                }),
              );
              setOpen(null);
              onReplied();
            }}
          />
        ) : null}
        {error ? <ProblemNotice title="That didn’t work" detail={error.message} /> : null}
        {note ? (
          <p className="small muted" role="status">
            {note}
          </p>
        ) : null}
      </div>
    </div>
  );
}

function GiftPicker({ comment, onChanged, onClose }: { comment: Comment; onChanged: (c: Comment) => void; onClose: () => void }) {
  const { api } = useApi();
  const [gifts, setGifts] = useState<Schemas["Gift"][]>([]);
  const [coins, setCoins] = useState<number | null>(null);
  const [picked, setPicked] = useState<Schemas["Gift"] | null>(null);
  const [sent, setSent] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<Error | null>(null);
  useEffect(() => {
    api
      .GET("/coins/gifts")
      .then((r) => setGifts(unwrap(r).items))
      .catch((e: Error) => setError(e));
    api
      .GET("/coins/wallet")
      .then((r) => setCoins(unwrap(r).coins))
      .catch(() => undefined);
  }, [api]);
  const short = !!picked && coins !== null && coins < picked.coins;

  async function send() {
    if (!picked) return;
    setBusy(true);
    setError(null);
    try {
      const r = unwrap(
        await api.POST("/comments/{comment_id}/gifts", {
          params: { path: { comment_id: comment.id }, header: { "Idempotency-Key": idempotencyKey() } },
          body: { gift_id: picked.id, count: 1 },
        }),
      );
      setCoins(r.balance);
      setSent(`${picked.name} sent. Everyone can see it on the comment.`);
      const fresh = await api.GET("/comments/{comment_id}", { params: { path: { comment_id: comment.id } } });
      if (fresh.data) onChanged(fresh.data);
    } catch (e) {
      setError(e as Error);
    } finally {
      setBusy(false);
    }
  }
  if (sent) {
    return (
      <div className="comment-menu">
        <p className="small" role="status">
          {sent}
        </p>
        <Button onClick={onClose}>Done</Button>
      </div>
    );
  }
  return (
    <div className="gift-picker">
      <p className="small muted">
        {coins === null ? "…" : `${coins.toLocaleString("en")} coins`} · <Link href="/coins">Get coins</Link>
      </p>
      <div className="gift-grid" role="group" aria-label="Gifts">
        {gifts.map((g) => (
          <button key={g.id} type="button" className="gift-tile" aria-pressed={picked?.id === g.id} onClick={() => setPicked(g)}>
            <Icon name={g.icon} size={28} filled style={{ color: "var(--lp-accent)" }} />
            <span>{g.name}</span>
            <span className="muted small">
              {g.coins} {g.coins === 1 ? "coin" : "coins"}
            </span>
          </button>
        ))}
      </div>
      {error ? <ProblemNotice title="Your gift was not sent" detail={error.message} /> : null}
      {short ? <p className="small">You need {(picked.coins - (coins ?? 0)).toLocaleString("en")} more coins for this gift.</p> : null}
      <div className="row">
        <Button variant="primary" disabled={!picked || short || busy} onClick={() => void send()}>
          {picked ? `Send ${picked.name}` : "Pick a gift"}
        </Button>
        <Button variant="ghost" onClick={onClose}>
          Cancel
        </Button>
      </div>
      <p className="small muted">Only people who confirmed they are 18 or older can receive gifts.</p>
    </div>
  );
}
