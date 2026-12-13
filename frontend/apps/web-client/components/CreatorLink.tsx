"use client";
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
