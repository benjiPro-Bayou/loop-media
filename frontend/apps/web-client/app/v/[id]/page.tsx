"use client";
import { idempotencyKey, ProblemError, unwrap, type Comment, type Video } from "@loop/api-client";
import { Avatar, Button, Icon, ProblemNotice, timeAgo } from "@loop/ui";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { PinnedProduct } from "@/components/PinnedProduct";
import { CreatorLink } from "@/components/CreatorLink";
import { VideoFrame, creatorLabel, renderCaption } from "@/components/VideoCard";
import { useWatchTime } from "@/lib/analytics";
import { useApi } from "@/lib/api";
import { config } from "@/lib/config";

// W2 Video detail: large player on the left, panel on the right with the
// creator card, copy link, and the comments list with an input at the bottom.
export default function VideoPage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const { api, me } = useApi();
  const [video, setVideo] = useState<Video | null>(null);
  const [comments, setComments] = useState<Comment[]>([]);
  const [cursor, setCursor] = useState<string | null | undefined>(undefined);
  const [error, setError] = useState<Error | null>(null);
  const [draft, setDraft] = useState("");
  const [posting, setPosting] = useState(false);
  const [postError, setPostError] = useState<Error | null>(null);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    api.GET("/videos/{video_id}", { params: { path: { video_id: id } } }).then((r) => setVideo(unwrap(r))).catch((e: Error) => setError(e));
  }, [api, id]);

  const loadComments = useCallback(async () => {
    if (cursor === null) return;
    try {
      const page = unwrap(
        await api.GET("/videos/{video_id}/comments", { params: { path: { video_id: id }, query: { limit: 20, ...(cursor ? { cursor } : {}) } } }),
      );
      setComments((prev) => [...prev, ...page.items]);
      setCursor(page.next_cursor);
    } catch (e) {
      setError(e as Error);
    }
  }, [api, id, cursor]);

  useEffect(() => {
    if (video?.state === "published" && cursor === undefined) void loadComments();
  }, [video, cursor, loadComments]);

  async function post(e: FormEvent) {
    e.preventDefault();
    const body = draft.trim();
    if (!body) return;
    setPosting(true);
    setPostError(null);
    try {
      const c = unwrap(
        await api.POST("/videos/{video_id}/comments", {
          params: { path: { video_id: id }, header: { "Idempotency-Key": idempotencyKey() } },
          body: { body },
        }),
      );
      setComments((prev) => [c, ...prev]);
      setDraft("");
    } catch (err) {
      setPostError(err as Error);
    } finally {
      setPosting(false);
    }
  }

  useWatchTime(video?.state === "published" ? video.id : undefined, "link");
  const link = `${config.publicOrigin}/v/${id}`;
  return (
    <div className="video-page">
      <section className="video-stage">
        <button type="button" className="round video-close" aria-label="Close" onClick={() => (history.length > 1 ? router.back() : router.push("/"))}>
          <Icon name="close" />
        </button>
        {video ? <VideoFrame video={video} className="video-large" /> : <div className="lp-video-placeholder video-large" />}
      </section>
      <aside className="video-panel">
        {error ? <ProblemNotice title={error instanceof ProblemError && error.status === 404 ? "Video not found" : "Something went wrong"} detail={error.message} /> : null}
        {video ? (
          <>
            <div className="creator-card">
              <div className="row">
                <Avatar name={creatorLabel(video.creator_id)} size={44} />
                <div>
                  <CreatorLink id={video.creator_id} />
                  <div className="muted small">{timeAgo(video.published_at ?? video.created_at)}</div>
                </div>
              </div>
              {video.caption ? <p>{renderCaption(video.caption)}</p> : null}
              {video.remix ? (
                <p className="muted small row">
                  <Icon name={video.remix.kind === "stitch" ? "content_cut" : "view_column"} size={16} />
                  <Link href={`/v/${video.remix.video_id}`}>{video.remix.kind === "stitch" ? "Stitched from the original" : "Duet with the original"}</Link>
                </p>
              ) : null}
              {video.location ? (
                <p className="muted small row">
                  <Icon name="location_on" size={16} /> {video.location}
                </p>
              ) : null}
            </div>
            <PinnedProduct target="videos" id={video.id} mine={video.creator_id === me?.id} />
            <div className="copy-link">
              <span className="muted">{link}</span>
              <button
                type="button"
                className="link-btn"
                onClick={() => {
                  void navigator.clipboard.writeText(link).then(() => setCopied(true));
                }}
              >
                {copied ? "Copied" : "Copy link"}
              </button>
            </div>
            <div className="panel-tabs" role="tablist">
              <span role="tab" aria-selected="true">Comments</span>
            </div>
            <ul className="comments" aria-label="Comments">
              {video.state !== "published" ? <li className="muted">Comments open when the video is published.</li> : null}
              {video.state === "published" && comments.length === 0 ? <li className="muted">No comments yet. Be the first.</li> : null}
              {comments.map((c) => {
                const name = c.author_id === me?.id ? (me.handle ?? "you") : `user-${c.author_id.slice(0, 6)}`;
                return (
                  <li key={c.id} className="comment">
                    <Avatar name={name} size={36} />
                    <div>
                      <div className="muted small">{name}</div>
                      <div>{c.body}</div>
                      <div className="muted small">{timeAgo(c.created_at)}</div>
                    </div>
                  </li>
                );
              })}
              {cursor ? (
                <li>
                  <Button variant="ghost" onClick={() => void loadComments()}>Load more</Button>
                </li>
              ) : null}
            </ul>
            {video.allow_comments === false && video.creator_id !== me?.id ? (
              <p className="muted small comment-input">The creator turned comments off for this video.</p>
            ) : (
              <form className="comment-input" onSubmit={post}>
                {postError ? <ProblemNotice title="Comment not posted" detail={postError.message} /> : null}
                <div className="row">
                  <input
                    className="lp-input lp-field"
                    placeholder="Add comment…"
                    aria-label="Add comment"
                    maxLength={2000}
                    value={draft}
                    disabled={video.state !== "published"}
                    onChange={(e) => setDraft(e.target.value)}
                  />
                  <button type="submit" className="link-btn" disabled={posting || !draft.trim() || video.state !== "published"}>
                    Post
                  </button>
                </div>
              </form>
            )}
          </>
        ) : null}
        {!video && !error ? <div className="lp-empty">Loading…</div> : null}
        <Link href="/" className="sr-only">Back to the feed</Link>
      </aside>
    </div>
  );
}
