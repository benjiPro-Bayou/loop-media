"use client";
import { idempotencyKey, unwrap } from "@loop/api-client";
import { Avatar, Button, Icon, ProblemNotice } from "@loop/ui";
import Link from "next/link";
import { useEffect, useState } from "react";
import { useApi } from "@/lib/api";
import { useProfile, useVideo } from "@/lib/people";

// Sending a video to a chat, and showing it there (ADR 0067).

/** The text of a shared video sent without a note. */
export const SHARED_VIDEO = "Shared a video";

/** Pick who gets the video: people you chat with or follow. */
export function SendVideo({ id }: { id: string }) {
  const { api, me } = useApi();
  const [open, setOpen] = useState(false);
  const [note, setNote] = useState("");
  const [people, setPeople] = useState<string[] | null>(null);
  const [error, setError] = useState<Error | null>(null);
  const myId = me?.id;
  useEffect(() => {
    if (!open || !myId) return;
    let live = true;
    setError(null);
    Promise.all([
      api.GET("/conversations", { params: { query: { limit: 50 } } }).then(unwrap),
      api.GET("/users/{user_id}/following", { params: { path: { user_id: myId }, query: { limit: 50 } } }).then(unwrap),
    ])
      .then(([chats, following]) => live && setPeople([...new Set([...chats.items.map((c) => c.other_user_id), ...following.items.map((u) => u.id)])]))
      .catch((e: Error) => live && setError(e));
    return () => {
      live = false;
    };
  }, [api, myId, open]);
  if (!open) {
    return (
      <Button variant="ghost" onClick={() => setOpen(true)}>
        <Icon name="send" size={18} /> Send
      </Button>
    );
  }
  return (
    <section className="send-video creator-card" aria-label="Send to">
      <div className="row between">
        <strong>Send to</strong>
        <Button variant="ghost" onClick={() => setOpen(false)}>
          Close
        </Button>
      </div>
      <input type="text" aria-label="Add a message" placeholder="Add a message…" maxLength={1000} value={note} onChange={(e) => setNote(e.target.value)} />
      {error ? <ProblemNotice title="Could not load your chats" detail={error.message} /> : null}
      {people?.length ? (
        <ul className="people">
          {people.map((p) => (
            <Person key={p} id={p} videoId={id} note={note} />
          ))}
        </ul>
      ) : people ? (
        <p className="muted">Nobody to send it to yet. People you follow or chat with show up here.</p>
      ) : !error ? (
        <p className="muted">Loading…</p>
      ) : null}
    </section>
  );
}

function Person({ id, videoId, note }: { id: string; videoId: string; note: string }) {
  const { api } = useApi();
  const p = useProfile(id);
  const [state, setState] = useState<"idle" | "sending" | "sent" | "failed">("idle");
  if (!p) return null;
  async function send() {
    setState("sending");
    try {
      const c = unwrap(await api.POST("/conversations", { body: { user_id: id } }));
      unwrap(
        await api.POST("/conversations/{conversation_id}/messages", {
          params: { path: { conversation_id: c.id }, header: { "Idempotency-Key": idempotencyKey() } },
          body: { body: note.trim() || SHARED_VIDEO, video_id: videoId },
        }),
      );
      setState("sent");
    } catch {
      setState("failed");
    }
  }
  return (
    <li className="person">
      <Avatar name={p.display_name || p.handle} src={p.photo_url} size={40} />
      <div className="grow">
        <strong>{p.display_name}</strong>
        <div className="muted small" role={state === "failed" ? "alert" : undefined}>
          {state === "failed" ? "Not sent. They may not accept messages from you." : `@${p.handle}`}
        </div>
      </div>
      {state === "sent" ? (
        <span className="muted small" role="status">
          Sent
        </span>
      ) : (
        <Button variant="primary" disabled={state === "sending"} onClick={() => void send()}>
          Send<span className="sr-only"> to @{p.handle}</span>
        </Button>
      )}
    </li>
  );
}

/** A video in a chat. */
export function SharedVideo({ id }: { id: string }) {
  const video = useVideo(id);
  const creator = useProfile(video?.creator_id);
  if (video === null) return <p className="shared-video muted small">This video isn’t available.</p>;
  return (
    <Link href={`/v/${id}`} className="shared-video">
      {/* eslint-disable-next-line @next/next/no-img-element */}
      {video?.playback ? <img src={video.playback.thumbnail_url} alt="" /> : null}
      <strong className="small">{creator ? `@${creator.handle}` : "Shared video"}</strong>
      {video?.caption ? <span className="muted small">{video.caption}</span> : null}
    </Link>
  );
}
