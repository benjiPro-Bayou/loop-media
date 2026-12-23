"use client";
import { idempotencyKey, unwrap, type Schemas } from "@loop/api-client";
import { Avatar, Button, Icon, onTabListKeyDown, ProblemNotice, timeAgo } from "@loop/ui";
import Link from "next/link";
import { useCallback, useEffect, useRef, useState } from "react";
import { AppShell } from "@/components/AppShell";
import { SHARED_VIDEO, SharedVideo } from "@/components/SendVideo";
import { useApi } from "@/lib/api";
import { useProfile } from "@/lib/people";

// Inbox (phone screens 14/15 on the web): Activity (notifications,
// mentions included), Messages and message Requests on the left; the open
// conversation on the right. Everything refreshes every 10 s (no realtime
// channel on the web yet).
type Notification = Schemas["Notification"];
type Conversation = Schemas["Conversation"];
const TABS = ["Activity", "Messages", "Requests"] as const;
type Tab = (typeof TABS)[number];

const ACCOUNT_TEXT: Record<string, string> = {
  restrict: "Your account was restricted: you can’t post, comment or message for now.",
  suspend: "Your account was suspended.",
  ban: "Your account was banned.",
  reinstate: "Your account is back in good standing.",
  strike: "Your account received a strike.",
};

function describe(n: Notification): string {
  switch (n.kind) {
    case "follow":
      return "started following you.";
    case "follow_request":
      return "asked to follow you.";
    case "follow_accepted":
      return "accepted your follow request.";
    case "like":
      return "liked your video.";
    case "comment":
      return "commented on your video.";
    case "comment_reply":
      return "replied to your comment.";
    case "comment_gift":
      return `sent you a ${n.status || "gift"} for your comment.`;
    case "mention":
      return n.comment_id ? "mentioned you in a comment." : "mentioned you in a video.";
    case "new_post":
      return "posted a new video.";
    case "report_decided":
      return n.status === "action_taken" ? "We reviewed your report and took action. Thanks for keeping Loop safe." : "We reviewed your report and found no violation.";
    case "upload_rejected":
      if (n.status === "blocked") return "Your upload can’t be published because it breaks Loop’s rules.";
      return n.status === "too_long" ? "Your upload is longer than 10 minutes." : "Your upload couldn’t be processed.";
    case "support_reply":
      return n.status === "solved" ? "Support answered and marked your request solved." : "Support replied to your request.";
    case "account_action":
      return ACCOUNT_TEXT[n.status] ?? "There’s an update on your account status.";
    case "video_removed":
      return `Your video was removed${n.status ? ` for ${n.status.toLowerCase()}` : ""}. You can appeal in the app.`;
    case "appeal_decided":
      return n.status === "overturned" ? "We reviewed your appeal again and reversed our decision." : "We reviewed your appeal again and kept our decision.";
  }
}

function ActivityRow({ n }: { n: Notification }) {
  const actor = useProfile(n.actor_id);
  const text = describe(n);
  const who = n.actor_id ? (
    <Link href={`/u/${n.actor_id}`}>
      <strong>{actor?.display_name ?? "Someone"}</strong>
    </Link>
  ) : null;
  return (
    <li data-unread={!n.read}>
      <Avatar name={n.actor_id ? (actor?.display_name ?? "?") : "Loop"} src={actor?.photo_url} size={40} />
      <p>
        {who} {n.video_id ? <Link href={`/v/${n.video_id}`}>{text}</Link> : n.kind === "follow_request" ? <Link href="/follow-requests">{text}</Link> : text}
        <br />
        <span className="muted small">{timeAgo(n.created_at)}</span>
      </p>
    </li>
  );
}

function ConversationRow({ c, open }: { c: Conversation; open?: string | undefined }) {
  const other = useProfile(c.other_user_id);
  return (
    <li>
      <Link href={`/messages/${c.id}`} className="inbox-item" aria-current={open === c.id ? "true" : undefined}>
        <Avatar name={other?.display_name ?? "?"} src={other?.photo_url} size={44} />
        <div className="grow">
          <strong>{other?.display_name ?? "…"}</strong>
          <p className="muted small">{c.last_message?.body ?? "No messages yet"}</p>
        </div>
        {c.unread ? <span className="unread-dot" aria-label="Unread" /> : null}
      </Link>
    </li>
  );
}

function Thread({ id, onChanged }: { id: string; onChanged: () => void }) {
  const { api, me } = useApi();
  const [msgs, setMsgs] = useState<Schemas["Message"][]>([]);
  const [conv, setConv] = useState<Conversation | null>(null);
  const [draft, setDraft] = useState("");
  const [error, setError] = useState<Error | null>(null);
  const [sending, setSending] = useState(false);
  const end = useRef<HTMLLIElement>(null);
  const other = useProfile(conv?.other_user_id);

  const load = useCallback(async () => {
    try {
      const page = unwrap(await api.GET("/conversations/{conversation_id}/messages", { params: { path: { conversation_id: id }, query: { limit: 50 } } }));
      setMsgs([...page.items].reverse());
      setError(null);
      void api.POST("/conversations/{conversation_id}/read", { params: { path: { conversation_id: id } } });
    } catch (e) {
      setError(e as Error);
    }
  }, [api, id]);
  useEffect(() => {
    void load();
    const t = setInterval(() => void load(), 10_000);
    return () => clearInterval(t);
  }, [load]);
  useEffect(() => {
    // The conversation's other member and request state come from the lists.
    void Promise.all([
      api.GET("/conversations", { params: { query: { limit: 50 } } }).then(unwrap),
      api.GET("/conversations", { params: { query: { requests: true, limit: 50 } } }).then(unwrap),
    ])
      .then(([a, b]) => setConv([...a.items, ...b.items].find((c) => c.id === id) ?? null))
      .catch(() => undefined);
  }, [api, id]);
  useEffect(() => {
    // No implicit return: newer Chrome answers with a promise, which React
    // would take for a cleanup function and crash on.
    void end.current?.scrollIntoView({ block: "end" });
  }, [msgs.length]);

  async function send() {
    const body = draft.trim();
    if (!body) return;
    setSending(true);
    try {
      const m = unwrap(
        await api.POST("/conversations/{conversation_id}/messages", {
          params: { path: { conversation_id: id }, header: { "Idempotency-Key": idempotencyKey() } },
          body: { body },
        }),
      );
      setMsgs((xs) => [...xs, m]);
      setDraft("");
      onChanged();
    } catch (e) {
      setError(e as Error);
    } finally {
      setSending(false);
    }
  }

  async function accept() {
    await api.PUT("/conversations/{conversation_id}/acceptance", { params: { path: { conversation_id: id } } });
    setConv((c) => (c ? { ...c, request: false } : c));
    onChanged();
  }

  return (
    <section className="thread" aria-label="Conversation">
      <div className="thread-head">
        <Link href="/inbox" className="round" aria-label="Back to inbox">
          <Icon name="arrow_back" />
        </Link>
        <Avatar name={other?.display_name ?? "?"} src={other?.photo_url} size={40} />
        <div className="grow">
          {conv ? (
            <Link href={`/u/${conv.other_user_id}`}>
              <strong>{other?.display_name ?? "…"}</strong>
            </Link>
          ) : null}
          <div className="muted small">{other ? `@${other.handle}` : ""}</div>
        </div>
      </div>
      {conv?.request ? (
        <div className="request-bar">
          <span className="grow">{other?.display_name ?? "This person"} wants to send you a message. They won’t know you’ve seen it until you accept.</span>
          <Button variant="primary" onClick={() => void accept()}>
            Accept
          </Button>
        </div>
      ) : null}
      <ul className="thread-msgs" aria-label="Messages" aria-live="polite">
        {msgs.map((m) => (
          <li key={m.id} className={m.video_id ? `shared${m.sender_id === me?.id ? " mine" : ""}` : `bubble${m.sender_id === me?.id ? " mine" : ""}`}>
            {m.video_id ? <SharedVideo id={m.video_id} /> : null}
            {!m.video_id ? m.body : m.body !== SHARED_VIDEO ? <span className={`bubble${m.sender_id === me?.id ? " mine" : ""}`}>{m.body}</span> : null}
          </li>
        ))}
        <li ref={end} aria-hidden style={{ listStyle: "none" }} />
      </ul>
      <form
        className="thread-say"
        onSubmit={(e) => {
          e.preventDefault();
          void send();
        }}
      >
        {error ? <ProblemNotice title="Message not sent" detail={error.message} /> : null}
        <input aria-label="Message" placeholder="Send a message…" maxLength={2000} value={draft} onChange={(e) => setDraft(e.target.value)} />
        <Button variant="primary" type="submit" disabled={sending || !draft.trim()}>
          Send
        </Button>
      </form>
    </section>
  );
}

export function Inbox({ open }: { open?: string }) {
  const { api } = useApi();
  const [tab, setTab] = useState<Tab>(open ? "Messages" : "Activity");
  const [activity, setActivity] = useState<Notification[] | null>(null);
  const [convs, setConvs] = useState<Conversation[] | null>(null);
  const [requests, setRequests] = useState<Conversation[] | null>(null);
  const [error, setError] = useState<Error | null>(null);

  const loadConvs = useCallback(() => {
    api
      .GET("/conversations", { params: { query: { limit: 50 } } })
      .then((r) => setConvs(unwrap(r).items))
      .catch((e: Error) => setError(e));
    api
      .GET("/conversations", { params: { query: { requests: true, limit: 50 } } })
      .then((r) => setRequests(unwrap(r).items))
      .catch(() => setRequests([]));
  }, [api]);
  const loadActivity = useCallback(async () => {
    try {
      const { items } = unwrap(await api.GET("/notifications", { params: { query: { limit: 50 } } }));
      // What was new when this page opened stays marked while it is open.
      setActivity((prev) => {
        const fresh = new Set(prev?.filter((n) => !n.read).map((n) => n.id));
        return items.map((n) => (fresh.has(n.id) ? { ...n, read: false } : n));
      });
      setError(null);
      if (items.some((n) => !n.read)) void api.POST("/notifications/read");
    } catch (e) {
      setError(e as Error);
    }
  }, [api]);
  useEffect(() => {
    const load = () => {
      void loadActivity();
      loadConvs();
    };
    load();
    const t = setInterval(load, 10_000);
    return () => clearInterval(t);
  }, [loadActivity, loadConvs]);

  const list = tab === "Messages" ? convs : requests;
  return (
    <AppShell>
      <div className="inbox" data-open={open ? "true" : "false"}>
        <div className="inbox-list">
          <div className="tabs" role="tablist" aria-label="Inbox" onKeyDown={onTabListKeyDown}>
            {TABS.map((t) => (
              <button key={t} type="button" role="tab" className="tab" aria-selected={tab === t} tabIndex={tab === t ? 0 : -1} onClick={() => setTab(t)}>
                {t}
                {t === "Requests" && requests?.length ? ` (${requests.length})` : ""}
              </button>
            ))}
          </div>
          {error ? <ProblemNotice title="Could not load your inbox" detail={error.message} /> : null}
          <div role="tabpanel" aria-label={tab}>
            {tab === "Activity" ? (
              activity ? (
                activity.length ? (
                  <ul className="activity">
                    {activity.map((n) => (
                      <ActivityRow key={n.id} n={n} />
                    ))}
                  </ul>
                ) : (
                  <p className="muted" style={{ padding: 20 }}>
                    Likes, comments, new followers and mentions show up here.
                  </p>
                )
              ) : (
                <p className="muted" style={{ padding: 20 }}>
                  Loading…
                </p>
              )
            ) : list ? (
              list.length ? (
                <ul className="inbox-items">
                  {list.map((c) => (
                    <ConversationRow key={c.id} c={c} open={open} />
                  ))}
                </ul>
              ) : (
                <p className="muted" style={{ padding: 20 }}>
                  {tab === "Messages" ? "Message someone from their profile." : "No message requests."}
                </p>
              )
            ) : (
              <p className="muted" style={{ padding: 20 }}>
                Loading…
              </p>
            )}
          </div>
        </div>
        {open ? (
          <Thread id={open} onChanged={loadConvs} />
        ) : (
          <div className="thread" style={{ display: "grid", placeItems: "center" }}>
            <p className="muted">Pick a conversation.</p>
          </div>
        )}
      </div>
    </AppShell>
  );
}
