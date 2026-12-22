"use client";
import { unwrap, type Video } from "@loop/api-client";
import { Button, Icon, ProblemNotice } from "@loop/ui";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { AppShell } from "@/components/AppShell";
import { LikeSave } from "@/components/VideoActions";
import { PersonAvatar } from "@/components/CreatorLink";
import { CaptionBlock, VideoFrame, creatorLabel } from "@/components/VideoCard";
import { useWatchTime } from "@/lib/analytics";
import { useApi } from "@/lib/api";

// W1 Feed: one vertical video at a time, action column on the right,
// keyboard up and down to move through the feed (cursor pagination).
export default function FeedPage() {
  const { api } = useApi();
  const [items, setItems] = useState<Video[]>([]);
  const [cursor, setCursor] = useState<string | null | undefined>(undefined);
  const [index, setIndex] = useState(0);
  const [error, setError] = useState<Error | null>(null);
  const [loading, setLoading] = useState(false);

  const loadMore = useCallback(async () => {
    if (loading || cursor === null) return;
    setLoading(true);
    setError(null);
    try {
      const page = unwrap(await api.GET("/feed", { params: { query: { limit: 10, ...(cursor ? { cursor } : {}) } } }));
      setItems((prev) => [...prev, ...page.items]);
      setCursor(page.next_cursor);
    } catch (e) {
      setError(e as Error);
    } finally {
      setLoading(false);
    }
  }, [api, cursor, loading]);

  useEffect(() => {
    // Not after a failure: that would ask again without a pause.
    if (cursor === undefined && !error) void loadMore();
  }, [cursor, error, loadMore]);

  const move = useCallback(
    (d: number) => {
      setIndex((i) => {
        const next = Math.max(0, Math.min(items.length - 1, i + d));
        if (next >= items.length - 2) void loadMore();
        return next;
      });
    },
    [items.length, loadMore],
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
        <div className="feed-tabs" role="tablist">
          <span role="tab" aria-selected="true" className="feed-tab">For You</span>
        </div>
        {error ? (
          <div className="feed-empty">
            <ProblemNotice title="Could not load the feed" detail={error.message} />
            <Button onClick={() => void loadMore()}>Try again</Button>
          </div>
        ) : null}
        {!video && !loading && !error ? (
          <div className="lp-empty feed-empty">
            <p>No published videos yet.</p>
            <Link href="/upload" className="lp-btn" data-variant="primary">Upload a video</Link>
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
              <Link href={`/u/${video.creator_id}`} aria-label="Creator’s profile">
                <PersonAvatar id={video.creator_id} size={48} />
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
              <button type="button" className="round" aria-label="Next video" onClick={() => move(1)} disabled={index >= items.length - 1 && cursor === null}>
                <Icon name="keyboard_arrow_down" />
              </button>
            </div>
          </div>
        ) : null}
      </div>
    </AppShell>
  );
}
