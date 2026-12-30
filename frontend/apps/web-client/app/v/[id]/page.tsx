"use client";
import { ProblemError, unwrap, type Video } from "@loop/api-client";
import { Avatar, Icon, ProblemNotice, timeAgo } from "@loop/ui";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { Comments } from "@/components/Comments";
import { PinnedProduct } from "@/components/PinnedProduct";
import { FollowButton, LikeSave, ManageVideo, ReportVideo } from "@/components/VideoActions";
import { CreatorLink } from "@/components/CreatorLink";
import { SendVideo } from "@/components/SendVideo";
import { VideoFrame, renderCaption } from "@/components/VideoCard";
import { useWatchTime } from "@/lib/analytics";
import { useApi } from "@/lib/api";
import { config } from "@/lib/config";
import { useProfile } from "@/lib/people";

// W2 Video detail: large player on the left, panel on the right with the
// creator card, like, save, report (or edit and delete for your own), copy link, and the comments list with an input at the bottom.
export default function VideoPage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const { api, me } = useApi();
  const [video, setVideo] = useState<Video | null>(null);
  const [error, setError] = useState<Error | null>(null);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    api.GET("/videos/{video_id}", { params: { path: { video_id: id } } }).then((r) => setVideo(unwrap(r))).catch((e: Error) => setError(e));
  }, [api, id]);

  useWatchTime(video?.state === "published" ? video.id : undefined, "link");
  const creator = useProfile(video?.creator_id);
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
                <Avatar name={creator?.display_name ?? "?"} src={creator?.photo_url} size={44} />
                <div className="grow">
                  <CreatorLink id={video.creator_id} />
                  <div className="muted small">{timeAgo(video.published_at ?? video.created_at)}</div>
                </div>
                <FollowButton id={video.creator_id} />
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
            <div className="video-actions">
              {video.state === "published" ? <LikeSave video={video} /> : null}
              <span className="grow" />
              {me && video.state === "published" ? <SendVideo id={video.id} /> : null}
              {video.creator_id === me?.id ? (
                <ManageVideo video={video} onChanged={setVideo} onDeleted={() => router.push(`/u/${video.creator_id}`)} />
              ) : me ? (
                <ReportVideo video={video} />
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
            <Comments video={video} />
          </>
        ) : null}
        {!video && !error ? <div className="lp-empty">Loading…</div> : null}
        <Link href="/" className="sr-only">Back to the feed</Link>
      </aside>
    </div>
  );
}
