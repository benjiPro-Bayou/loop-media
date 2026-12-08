import type { Video } from "@loop/api-client";
import { timeAgo } from "@loop/ui";

/** Short label for a creator until profiles are in the API (S6). */
export function creatorLabel(id: string): string {
  return `creator-${id.slice(0, 6)}`;
}

const STATE_LABEL: Record<Video["state"], string> = {
  awaiting_upload: "Waiting for upload",
  uploaded: "Uploaded · processing starts soon",
  processing: "Processing",
  published: "Vertical video 9:16",
  rejected: "Not published",
  removed: "Removed",
};

/** The 9:16 player area. Playback URLs arrive with the media pipeline (S7). */
export function VideoFrame({ video, children, className }: { video: Video; children?: React.ReactNode; className?: string }) {
  return (
    <div className={`lp-video-placeholder video-frame ${className ?? ""}`} data-state={video.state}>
      <span>{STATE_LABEL[video.state]}</span>
      {children}
    </div>
  );
}

export function CaptionBlock({ video }: { video: Video }) {
  return (
    <div className="caption-block">
      <div>
        <strong>{creatorLabel(video.creator_id)}</strong>
        <span className="muted"> · {timeAgo(video.published_at ?? video.created_at)}</span>
      </div>
      {video.caption ? <p>{renderCaption(video.caption)}</p> : null}
    </div>
  );
}

/** Hashtags in bold, as in the design. */
export function renderCaption(text: string) {
  return text.split(/(#[\p{L}\p{N}_]+)/u).map((part, i) => (part.startsWith("#") ? <b key={i}>{part}</b> : <span key={i}>{part}</span>));
}
