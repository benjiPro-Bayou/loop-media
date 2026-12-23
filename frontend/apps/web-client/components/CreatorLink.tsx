"use client";
import { Avatar } from "@loop/ui";
import Link from "next/link";
import { useProfile } from "@/lib/people";

/** The creator's name, linking to their profile. */
export function CreatorLink({ id }: { id: string }) {
  const p = useProfile(id);
  return (
    <Link href={`/u/${id}`} className="creator-link">
      <strong>{p ? p.display_name : "…"}</strong>
      {p ? <span className="muted"> @{p.handle}</span> : null}
    </Link>
  );
}

/** A person's photo, or their initials, by ID. */
export function PersonAvatar({ id, size }: { id: string | null | undefined; size: number }) {
  const p = useProfile(id);
  return <Avatar name={p?.display_name || p?.handle || "?"} src={p?.photo_url} size={size} />;
}
