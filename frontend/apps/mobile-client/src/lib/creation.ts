import { useSyncExternalStore } from "react";
import type { Schemas } from "@loop/api-client";
import type { Edit } from "./edit";
import type { Look } from "./look";

// The clip being made: chosen sound, recorded file, camera look (filter,
// beauty, effect; ADR 0039) and edit (ADR 0046), shared by Create, Duet,
// Edit and Post while the user moves between them. The look stays for the
// next clip until the creator resets it; the edit starts again with each
// new clip. kind says what the file is: a video, a photo, or a text post
// (text holds the words; the upload is the text itself).
export interface Creation {
  // id is the picked sound on the server (ADR 0041); the media pipeline
  // puts its audio under the clip.
  sound: { id?: string; t: string; a: string } | null;
  uri: string | null;
  look: Look;
  edit: Edit;
  kind: "video" | "photo" | "text";
  text?: string;
  // remix makes the clip a Duet or Stitch of another video (ADR 0047);
  // by is the other creator's handle, for the Post screen.
  remix?: (Schemas["RemixRequest"] & { by?: string }) | null;
}
let state: Creation = { sound: null, uri: null, look: {}, edit: {}, kind: "video" };
const subs = new Set<() => void>();

export function setCreation(patch: Partial<Creation>) {
  state = { ...state, ...patch };
  subs.forEach((fn) => fn());
}

export function useCreation(): Creation {
  return useSyncExternalStore(
    (fn) => {
      subs.add(fn);
      return () => subs.delete(fn);
    },
    () => state,
  );
}
