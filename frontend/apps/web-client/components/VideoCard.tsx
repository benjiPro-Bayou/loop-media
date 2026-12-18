import type { Video } from "@loop/api-client";
import { timeAgo } from "@loop/ui";
import { CreatorLink } from "./CreatorLink";
import { Player } from "./Player";

/** Short label for a creator in accessible names (the visible name is CreatorLink). */
export function creatorLabel(id: string): string {
  return `creator-${id.slice(0, 6)}`;
}

const STATE_LABEL: Record<Video["state"], string> = {
  awaiting_upload: "Waiting for upload",
  uploaded: "Uploaded · processing starts soon",
  processing: "Processing",
  in_review: "In review · a moderator checks new accounts' first videos",
  scheduled: "Scheduled · it goes live at the time you picked",
  published: "Preparing playback",
  rejected: "Not published",
  removed: "Removed",
};

/** The 9:16 player area: the HLS player once the video is published, otherwise its state. */
export function VideoFrame({ video, children, className }: { video: Video; children?: React.ReactNode; className?: string }) {
  if (video.playback) {
    return (
      <div className={`video-frame video-playing ${className ?? ""}`} data-state={video.state}>
        <Player key={video.id} videoId={video.id} playback={video.playback} label={`Video by ${creatorLabel(video.creator_id)}`} />
        {video.state === "in_review" ? <span className="video-badge">{STATE_LABEL.in_review}</span> : null}
        {children}
      </div>
    );
  }
  const label = video.state === "rejected" && video.reject_reason ? REJECT_LABEL[video.reject_reason] : STATE_LABEL[video.state];
  return (
    <div className={`lp-video-placeholder video-frame ${className ?? ""}`} data-state={video.state}>
      <span>{label}</span>
      {children}
    </div>
  );
}

const REJECT_LABEL: Record<NonNullable<Video["reject_reason"]>, string> = {
  infected: "Not published · failed the safety scan",
  unreadable: "Not published · file could not be read",
  too_long: "Not published · longer than 10 minutes",
  blocked: "Not published · breaks Loop’s rules",
};

export function CaptionBlock({ video }: { video: Video }) {
  return (
    <div className="caption-block">
      <div>
        <CreatorLink id={video.creator_id} />
        <span className="muted"> · {video.promotion ? "Sponsored" : timeAgo(video.published_at ?? video.created_at)}</span>
      </div>
      {video.promotion ? (
        <a className="lp-btn" href={video.promotion.landing_url} target="_blank" rel="noopener noreferrer sponsored">
          Learn more<span className="sr-only"> about {video.promotion.advertiser_name} (opens in a new tab)</span>
        </a>
      ) : null}
      {video.caption ? <p>{renderCaption(video.caption)}</p> : null}
      {video.location ? <p className="muted small">{video.location}</p> : null}
    </div>
  );
}

/** Hashtags in bold, as in the design. */
export function renderCaption(text: string) {
  return text.split(/(#[\p{L}\p{N}_]+)/u).map((part, i) => (part.startsWith("#") ? <b key={i}>{part}</b> : <span key={i}>{part}</span>));
}
