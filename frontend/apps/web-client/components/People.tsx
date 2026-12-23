"use client";
import { unwrap, type LoopClient, type Schemas } from "@loop/api-client";
import { Avatar, Button, ProblemNotice } from "@loop/ui";
import Link from "next/link";
import { useCallback, useEffect, useState, type ReactNode } from "react";
import { VideoGrid } from "./Tiles";
import { useApi } from "@/lib/api";

// Paged lists of people and videos (ADR 0062).
interface Page<T> {
  items: T[];
  next_cursor?: string | null;
}
type Fetch<T> = (api: LoopClient, cursor?: string) => Promise<Page<T>>;

function usePages<T>(fetchPage: Fetch<T>) {
  const { api } = useApi();
  const [items, setItems] = useState<T[]>([]);
  const [cursor, setCursor] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<Error | null>(null);
  const load = useCallback(
    async (from?: string) => {
      setLoading(true);
      try {
        const page = await fetchPage(api, from);
        setItems((prev) => (from ? [...prev, ...page.items] : page.items));
        setCursor(page.next_cursor ?? null);
        setError(null);
      } catch (e) {
        setError(e as Error);
      } finally {
        setLoading(false);
      }
    },
    [api, fetchPage],
  );
  useEffect(() => {
    void load();
  }, [load]);
  const more =
    cursor && !loading ? (
      <Button variant="ghost" onClick={() => void load(cursor)}>
        Load more
      </Button>
    ) : null;
  const status = error ? <ProblemNotice title="Could not load this list" detail={error.message} /> : loading ? <p className="muted">Loading…</p> : null;
  return { items, more, status };
}

/** fetchPage must keep its identity between renders (useCallback). */
export function PeopleList({ fetchPage, empty, action }: { fetchPage: Fetch<Schemas["User"]>; empty: string; action: (u: Schemas["User"]) => ReactNode }) {
  const { items, more, status } = usePages(fetchPage);
  return (
    <>
      {items.length ? (
        <ul className="people">
          {items.map((u) => (
            <li key={u.id} className="person">
              <Avatar name={u.display_name || u.handle} src={u.photo_url} size={44} />
              <Link href={`/u/${u.id}`} className="grow">
                <strong>{u.display_name}</strong>
                <div className="muted small">@{u.handle}</div>
              </Link>
              {action(u)}
            </li>
          ))}
        </ul>
      ) : !status ? (
        <p className="muted">{empty}</p>
      ) : null}
      {status}
      {more}
    </>
  );
}

export function VideoPages({ fetchPage, empty }: { fetchPage: Fetch<Schemas["Video"]>; empty: string }) {
  const { items, more, status } = usePages(fetchPage);
  return (
    <>
      {items.length || (!status && !more) ? <VideoGrid videos={items} empty={empty} /> : null}
      {status}
      {more}
    </>
  );
}

export const listQuery = (cursor?: string) => ({ limit: 30, ...(cursor ? { cursor } : {}) });
export const savedVideos: Fetch<Schemas["Video"]> = async (api, cursor) => unwrap(await api.GET("/users/me/saves", { params: { query: listQuery(cursor) } }));
/** Accounts that a creator's followers also follow (ADR 0067). */
export function SuggestedAccounts({ id, action }: { id: string; action: (u: Schemas["User"]) => ReactNode }) {
  const load = useCallback<Fetch<Schemas["User"]>>(async (api) => unwrap(await api.GET("/users/{user_id}/suggestions", { params: { path: { user_id: id } } })), [id]);
  return (
    <section aria-label="Suggested accounts">
      <h2 className="comments-h">Suggested accounts</h2>
      <PeopleList fetchPage={load} empty="No suggested accounts yet." action={action} />
    </section>
  );
}

const blockedPeople: Fetch<Schemas["User"]> = async (api, cursor) => unwrap(await api.GET("/users/me/blocks", { params: { query: listQuery(cursor) } }));

/** The accounts you blocked, each with Unblock. */
export function BlockedAccounts() {
  return <PeopleList fetchPage={blockedPeople} empty="You haven’t blocked anyone." action={(u) => <BlockButton user={u} />} />;
}

const followRequests: Fetch<Schemas["User"]> = async (api, cursor) => unwrap(await api.GET("/users/me/follow-requests", { params: { query: listQuery(cursor) } }));

/** People asking to follow your private account (ADR 0063). */
export function FollowRequests() {
  return <PeopleList fetchPage={followRequests} empty="No follow requests. When your account is private, people who want to follow you show up here." action={(u) => <AnswerRequest user={u} />} />;
}

function AnswerRequest({ user }: { user: Schemas["User"] }) {
  const { api } = useApi();
  const [state, setState] = useState<"waiting" | "Accepted" | "Declined" | "Withdrawn">("waiting");
  async function answer(accept: boolean) {
    const path = { params: { path: { user_id: user.id } } };
    const r = accept ? await api.PUT("/users/me/follow-requests/{user_id}", path) : await api.DELETE("/users/me/follow-requests/{user_id}", path);
    if (!r.error) setState(accept ? "Accepted" : "Declined");
    else if (r.response.status === 404) setState("Withdrawn");
  }
  if (state !== "waiting") {
    return (
      <span className="muted small" role="status">
        {state}
      </span>
    );
  }
  return (
    <>
      <Button variant="primary" onClick={() => void answer(true)}>
        Accept<span className="sr-only"> @{user.handle}</span>
      </Button>
      <Button onClick={() => void answer(false)}>
        Decline<span className="sr-only"> @{user.handle}</span>
      </Button>
    </>
  );
}

/** Takes someone off your followers; they are not told. */
export function RemoveFollower({ user }: { user: Schemas["User"] }) {
  const { api } = useApi();
  const [gone, setGone] = useState(false);
  async function remove() {
    const r = await api.DELETE("/users/me/followers/{user_id}", { params: { path: { user_id: user.id } } });
    if (!r.error) setGone(true);
  }
  if (gone) {
    return (
      <span className="muted small" role="status">
        Removed
      </span>
    );
  }
  return (
    <Button onClick={() => void remove()}>
      Remove<span className="sr-only"> follower @{user.handle}</span>
    </Button>
  );
}

function BlockButton({ user }: { user: Schemas["User"] }) {
  const { api } = useApi();
  const [on, setOn] = useState(true);
  async function toggle() {
    const path = { params: { path: { user_id: user.id } } };
    const r = on ? await api.DELETE("/users/{user_id}/block", path) : await api.PUT("/users/{user_id}/block", path);
    if (!r.error) setOn(!on);
  }
  return (
    <Button onClick={() => void toggle()}>
      {on ? "Unblock" : "Block"}
      <span className="sr-only"> @{user.handle}</span>
    </Button>
  );
}
