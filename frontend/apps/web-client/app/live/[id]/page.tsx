"use client";
import { idempotencyKey, unwrap, type Schemas } from "@loop/api-client";
import { Avatar, formatCount, Icon, ProblemNotice } from "@loop/ui";
import Link from "next/link";
import { useParams } from "next/navigation";
import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { AppShell } from "@/components/AppShell";
import { PersonAvatar } from "@/components/CreatorLink";
import { LivePlayer } from "@/components/LivePlayer";
import { PinnedProduct } from "@/components/PinnedProduct";
import { useApi } from "@/lib/api";
import { config } from "@/lib/config";
import { followLabel, setFollow } from "@/lib/people";

// W7 LIVE (ADR 0020): the stream with LIVE badge and viewer count, the host
// with Follow and Share, and LIVE chat on the right. The page is a viewer
// heartbeat (every 15 s) and polls chat every 3 s. Viewers send gifts with
// their coins from the gift bar (ADR 0035); gifts show in the chat.
type Stream = Schemas["LiveStream"];
type Chat = Schemas["LiveChatMessage"];
type Profile = Schemas["UserProfile"];
type Gift = Schemas["Gift"];

export default function LivePage() {
  const { id } = useParams<{ id: string }>();
  const { api, me } = useApi();
  const [stream, setStream] = useState<Stream | null>(null);
  const [host, setHost] = useState<Profile | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [chat, setChat] = useState<Chat[]>([]);
  const cursor = useRef<string | null>(null);
  const [names, setNames] = useState<Record<string, string>>({});
  const asked = useRef(new Set<string>());
  const [draft, setDraft] = useState("");
  const [sendError, setSendError] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);
  const list = useRef<HTMLOListElement>(null);
  const [gifts, setGifts] = useState<Gift[]>([]);
  const [coins, setCoins] = useState<number | null>(null);
  const [giving, setGiving] = useState<string | null>(null);
  const viewing = stream?.status === "live" && !!me && stream.creator_id !== me.id;

  useEffect(() => {
    if (!viewing) return;
    void api.GET("/coins/gifts").then((r) => r.data && setGifts(r.data.items));
    void api.GET("/coins/wallet").then((r) => r.data && setCoins(r.data.coins));
  }, [api, viewing]);

  async function give(g: Gift) {
    setGiving(g.id);
    setSendError(null);
    const r = await api.POST("/live/streams/{stream_id}/gifts", {
      params: { path: { stream_id: id }, header: { "Idempotency-Key": idempotencyKey() } },
      body: { gift_id: g.id, count: 1 },
    });
    setGiving(null);
    if (r.data) {
      setCoins(r.data.balance);
      void pollChat();
    } else setSendError(r.response.status === 422 && r.error?.type?.endsWith("insufficient-coins") ? "Not enough coins. Get coins in the Loop app." : (r.error?.detail ?? "The gift was not sent."));
  }

  useEffect(() => {
    if (!me) return;
    const beat = () =>
      api.POST("/live/streams/{stream_id}/watch", { params: { path: { stream_id: id } } }).then((r) => {
        if (r.data) setStream(r.data);
        else setError(r.response.status === 404 ? "This LIVE isn’t available. It may have ended or never started." : (r.error?.detail ?? "Something went wrong"));
      });
    void beat();
    const t = setInterval(() => void beat(), 15_000);
    return () => clearInterval(t);
  }, [api, id, me]);

  const hostId = stream?.creator_id;
  useEffect(() => {
    if (!hostId) return;
    void api.GET("/users/{user_id}", { params: { path: { user_id: hostId } } }).then((r) => r.data && setHost(r.data));
  }, [api, hostId]);

  const pollChat = useCallback(async () => {
    const r = await api.GET("/live/streams/{stream_id}/chat", {
      params: { path: { stream_id: id }, query: { limit: 50, ...(cursor.current ? { cursor: cursor.current } : {}) } },
    });
    if (!r.data) return;
    const page = r.data;
    if (page.next_cursor) cursor.current = page.next_cursor;
    if (page.items.length) setChat((xs) => [...xs, ...page.items.filter((m) => !xs.some((x) => x.id === m.id))].slice(-200));
    const missing = [...new Set(page.items.map((m) => m.author_id))].filter((a) => !asked.current.has(a));
    for (const a of missing) {
      asked.current.add(a);
      void api.GET("/users/{user_id}", { params: { path: { user_id: a } } }).then((p) => p.data && setNames((n) => ({ ...n, [a]: p.data.handle })));
    }
  }, [api, id]);
  const live = stream?.status === "live";
  useEffect(() => {
    if (!live) return;
    void pollChat();
    const t = setInterval(() => void pollChat(), 3_000);
    return () => clearInterval(t);
  }, [live, pollChat]);
  useEffect(() => {
    list.current?.lastElementChild?.scrollIntoView({ block: "nearest" });
  }, [chat.length]);

  async function say(e: FormEvent) {
    e.preventDefault();
    const body = draft.trim();
    if (!body) return;
    setSendError(null);
    const r = await api.POST("/live/streams/{stream_id}/chat", {
      params: { path: { stream_id: id }, header: { "Idempotency-Key": idempotencyKey() } },
      body: { body },
    });
    if (r.error) return setSendError(r.error.detail ?? r.error.title);
    setDraft("");
    void pollChat();
  }

  async function follow() {
    if (!host) return;
    const f = await setFollow(api, host.id, !host.viewer_follows && !host.viewer_requested).catch(() => null);
    if (f) setHost({ ...host, ...f, followers_count: host.followers_count + Number(f.viewer_follows) - Number(host.viewer_follows) });
  }

  const share = async () => {
    await navigator.clipboard?.writeText(`${config.publicOrigin}/live/${id}`).catch(() => undefined);
    setCopied(true);
  };
  const handle = host ? `@${host.handle}` : "";
  return (
    <AppShell>
      <div className="live-page">
        <section className="live-main">
          {error ? <ProblemNotice title="LIVE" detail={error} /> : null}
          <div className="live-stage">
            {live && stream.playback ? (
              <LivePlayer url={stream.playback.hls_url} label={`LIVE stream by ${handle || "the host"}`} />
            ) : (
              <span className="live-stage-note">{stream ? "This LIVE has ended." : error ? "" : "Connecting…"}</span>
            )}
            {live && stream.reconnecting ? (
              <span className="live-stage-note live-reconnecting" role="status">
                The host&rsquo;s connection dropped. Reconnecting…
              </span>
            ) : null}
            {live ? (
              <div className="live-top">
                <span className="live-badge">LIVE</span>
                <span className="live-chip" aria-label={`${stream.viewers} watching`}>
                  <Icon name="visibility" size={16} /> {formatCount(stream.viewers)}
                </span>
              </div>
            ) : null}
          </div>
          {stream ? (
            <div className="live-host">
              <Avatar name={host?.display_name ?? "?"} src={host?.photo_url} size={48} />
              <div className="grow">
                <p className="live-host-line">
                  <strong>{host?.handle ?? " "}</strong>
                  <span className="muted"> · {stream.title}</span>
                </p>
                <p className="muted small">
                  {host ? `${formatCount(host.followers_count)} followers` : " "}
                  {stream.topic ? ` · ${stream.topic}` : ""}
                </p>
              </div>
              {host && me && host.id !== me.id ? (
                <button type="button" className={`lp-btn ${host.viewer_follows || host.viewer_requested ? "" : "live-follow"}`} aria-pressed={host.viewer_follows || !!host.viewer_requested} onClick={() => void follow()}>
                  {followLabel(host)}
                </button>
              ) : null}
              <button type="button" className="lp-btn" onClick={() => void share()}>
                <Icon name="reply" size={20} /> {copied ? "Link copied" : "Share"}
              </button>
            </div>
          ) : null}
        </section>
        <aside className="live-chat" aria-labelledby="chat-h">
          <h2 id="chat-h" className="live-chat-h">
            LIVE chat
          </h2>
          {stream?.status === "live" ? <PinnedProduct target="streams" id={id} mine={!!me && stream.creator_id === me.id} pollMs={30_000} /> : null}
          <ol className="live-chat-list" ref={list} aria-live="polite">
            {chat.map((m) => (
              <li key={m.id} className={m.gift ? "live-chat-gift" : undefined}>
                {m.gift ? <Icon name={m.gift.icon} size={28} /> : <PersonAvatar id={m.author_id} size={28} />}
                <p>
                  <strong>{names[m.author_id] ?? "viewer"}</strong> {m.body}
                </p>
              </li>
            ))}
          </ol>
          {viewing && gifts.length ? (
            <div className="live-gifts" role="group" aria-label="Send a gift">
              <span className="live-coins" aria-label={`${coins ?? 0} coins`}>
                <Icon name="monetization_on" size={18} /> {coins === null ? "—" : formatCount(coins)}
              </span>
              {gifts.map((g) => (
                <button key={g.id} type="button" className="live-gift" disabled={!!giving} onClick={() => void give(g)} aria-label={`Send ${g.name}, ${g.coins} ${g.coins === 1 ? "coin" : "coins"}`}>
                  <Icon name={g.icon} size={24} />
                  <span>{g.name}</span>
                  <span className="muted small">{g.coins}</span>
                </button>
              ))}
            </div>
          ) : null}
          {live ? (
            <form className="live-say" onSubmit={(e) => void say(e)}>
              {sendError ? (
                <p className="live-err" role="alert">
                  {sendError}
                </p>
              ) : null}
              <label className="sr-only" htmlFor="say">
                Say something nice
              </label>
              <input id="say" className="lp-input live-input" value={draft} maxLength={200} placeholder="Say something nice…" onChange={(e) => setDraft(e.target.value)} />
              <button type="submit" className="round" aria-label="Send" disabled={!draft.trim()}>
                <Icon name="send" />
              </button>
            </form>
          ) : (
            <p className="muted small live-say">
              <Link href="/live">See who else is LIVE</Link>
            </p>
          )}
        </aside>
      </div>
    </AppShell>
  );
}
