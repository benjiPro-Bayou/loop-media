"use client";
import { unwrap, type LoopClient } from "@loop/api-client";
import { onTabListKeyDown } from "@loop/ui";
import Link from "next/link";
import { useParams, useRouter, useSearchParams } from "next/navigation";
import { Suspense, useCallback } from "react";
import { AppShell } from "@/components/AppShell";
import { listQuery, PeopleList, RemoveFollower } from "@/components/People";
import { FollowButton } from "@/components/VideoActions";
import { useApi } from "@/lib/api";
import { useProfile } from "@/lib/people";

// Who a user follows and who follows them (ADR 0062). A private account
// shows its lists to its followers only.
const TABS = ["following", "followers"] as const;

function People() {
  const { id } = useParams<{ id: string }>();
  const list = useSearchParams().get("list") === "followers" ? "followers" : "following";
  const router = useRouter();
  const { me } = useApi();
  const p = useProfile(id);
  const fetchPage = useCallback(
    async (api: LoopClient, cursor?: string) => {
      const params = { path: { user_id: id }, query: listQuery(cursor) };
      return unwrap(list === "followers" ? await api.GET("/users/{user_id}/followers", { params }) : await api.GET("/users/{user_id}/following", { params }));
    },
    [id, list],
  );
  const hidden = p?.private_account && me?.id !== id && !p.viewer_follows;
  return (
    <div className="page">
      <h1 className="page-h1">
        <Link href={`/u/${id}`}>{p ? `@${p.handle}` : "…"}</Link>
      </h1>
      <div className="tabs" role="tablist" aria-label="People" onKeyDown={onTabListKeyDown}>
        {TABS.map((t) => (
          <button key={t} type="button" role="tab" className="tab" aria-selected={list === t} tabIndex={list === t ? 0 : -1} onClick={() => router.replace(`/u/${id}/people?list=${t}`)}>
            {t === "followers" ? "Followers" : "Following"}
          </button>
        ))}
      </div>
      <div role="tabpanel" aria-label={list}>
        <PeopleList
          key={list}
          fetchPage={fetchPage}
          empty={hidden ? "This account is private. Follow it to see its lists." : list === "followers" ? "No followers yet." : "Not following anyone yet."}
          action={(u) => (
            <>
              <FollowButton id={u.id} />
              {list === "followers" && me?.id === id ? <RemoveFollower user={u} /> : null}
            </>
          )}
        />
      </div>
    </div>
  );
}

export default function PeoplePage() {
  return (
    <AppShell>
      <Suspense>
        <People />
      </Suspense>
    </AppShell>
  );
}
