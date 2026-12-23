"use client";
import { Button, Icon, onTabListKeyDown, ProblemNotice } from "@loop/ui";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { AppShell } from "@/components/AppShell";
import { LikeSave } from "@/components/VideoActions";
import { PersonAvatar } from "@/components/CreatorLink";
import { CaptionBlock, VideoFrame, creatorLabel } from "@/components/VideoCard";
import { useWatchTime } from "@/lib/analytics";
import { useFeed, type FeedKind } from "@/lib/feed";

// W1 Feed: one vertical video at a time, action column on the right,
// keyboard up and down to move through the feed (cursor pagination).
export default function FeedPage() {
  const [tab, setTab] = useState<FeedKind>("forYou");
  const forYou = useFeed("forYou", true);
  const following = useFeed("following", tab === "following");
  const { items, loading, error, done, more } = tab === "forYou" ? forYou : following;
  const [index, setIndex] = useState(0);
  function open(t: FeedKind) {
    if (t === tab) return;
    setTab(t);
    setIndex(0);
  }

  const move = useCallback(
    (d: number) => {
      setIndex((i) => {
        const next = Math.max(0, Math.min(items.length - 1, i + d));
        if (next >= items.length - 2) more();
        return next;
      });
    },
    [items.length, more],
  );

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.target instanceof HTMLElement && ["INPUT", "TEXTAREA"].includes(e.target.tagName)) return;
      if (e.key === "ArrowDown") move(1);
      if (e.key === "ArrowUp") move(-1);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [move]);

  const video = items[index];
  useWatchTime(video?.state === "published" ? video.id : undefined, "feed");
  return (
    <AppShell>
      <div className="feed">
        <div className="feed-tabs" role="tablist" aria-label="Feed" onKeyDown={onTabListKeyDown}>
          {(["following", "forYou"] as const).map((t) => (
            <button key={t} type="button" role="tab" className="feed-tab" aria-selected={tab === t} tabIndex={tab === t ? 0 : -1} onClick={() => open(t)}>
              {t === "forYou" ? "For You" : "Following"}
            </button>
          ))}
        </div>
        {error ? (
          <div className="feed-empty">
            <ProblemNotice title="Could not load the feed" detail={error} />
            <Button onClick={more}>Try again</Button>
          </div>
        ) : null}
        {!video && !loading && !error ? (
          <div className="lp-empty feed-empty">
            {tab === "following" ? (
              <>
                <p>Nothing from people you follow yet. Follow creators from For You and their new videos show up here.</p>
                <Button onClick={() => open("forYou")}>Go to For You</Button>
              </>
            ) : (
              <>
                <p>No published videos yet.</p>
                <Link href="/upload" className="lp-btn" data-variant="primary">
                  Upload a video
                </Link>
              </>
            )}
          </div>
        ) : null}
        {video ? (
          <div className="feed-stage">
            <article className="feed-card" aria-label={`Video by ${creatorLabel(video.creator_id)}`}>
              <VideoFrame video={video}>
                <CaptionBlock video={video} />
              </VideoFrame>
            </article>
            <div className="feed-actions">
              <Link href={`/u/${video.creator_id}`}>
                <PersonAvatar id={video.creator_id} size={48} />
                <span className="sr-only">Creator’s profile</span>
              </Link>
              <LikeSave
                video={video}
                comments={
                  <Link href={`/v/${video.id}`} className="action" aria-label="Comments">
                    <span className="action-icon"><Icon name="chat_bubble" filled /></span>
                  </Link>
                }
              />
            </div>
            <div className="feed-nav">
              <button type="button" className="round" aria-label="Previous video" onClick={() => move(-1)} disabled={index === 0}>
                <Icon name="keyboard_arrow_up" />
              </button>
              <button type="button" className="round" aria-label="Next video" onClick={() => move(1)} disabled={index >= items.length - 1 && done}>
                <Icon name="keyboard_arrow_down" />
              </button>
            </div>
          </div>
        ) : null}
      </div>
    </AppShell>
  );
}
