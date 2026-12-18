"use client";
import type { Schemas } from "@loop/api-client";
import { Icon } from "@loop/ui";
import Link from "next/link";

// 9:16 video tiles for profile, search and sound grids: the published
// thumbnail when there is one, else the striped placeholder.
type Video = Schemas["Video"];

export function VideoGrid({ videos, empty }: { videos: Video[]; empty?: string }) {
  if (videos.length === 0 && empty) return <p className="muted">{empty}</p>;
  return (
    <ul className="tile-grid">
      {videos.map((v) => (
        <li key={v.id}>
          <Link href={`/v/${v.id}`} className="tile">
            <span className="sr-only">{v.caption ? `Video: ${v.caption.slice(0, 60)}` : "Video"}</span>
            {v.playback ? <img src={v.playback.thumbnail_url} alt="" loading="lazy" /> : null}
            {v.state !== "published" ? <span className="tile-state">{v.state === "scheduled" ? "Scheduled" : v.state.replace("_", " ")}</span> : null}
            {v.audience && v.audience !== "everyone" ? (
              <span className="tile-audience">
                <Icon name={v.audience === "friends" ? "group" : "lock"} size={14} />
              </span>
            ) : null}
          </Link>
        </li>
      ))}
    </ul>
  );
}
