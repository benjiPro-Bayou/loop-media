import type { Schemas } from "@loop/api-client";
import { useEffect, useRef, useState } from "react";

// HLS preview for case review: native HLS where the browser has it,
// hls.js otherwise. Muted with controls; reviewers scrub to the reported
// moment.
export function Player({ playback, startMs, label }: { playback: Schemas["Playback"]; startMs?: number | null; label: string }) {
  const ref = useRef<HTMLVideoElement>(null);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    let destroy: (() => void) | undefined;
    let cancelled = false;
    const seek = () => {
      // Reports carry the moment the reporter saw; stay inside the clip.
      if (startMs && Number.isFinite(el.duration)) el.currentTime = Math.min(startMs / 1000, Math.max(0, el.duration - 0.1));
    };
    el.addEventListener("loadedmetadata", seek, { once: true });
    if (el.canPlayType("application/vnd.apple.mpegurl")) {
      el.src = playback.hls_url;
    } else {
      void import("hls.js").then(({ default: Hls }) => {
        if (cancelled) return;
        if (!Hls.isSupported()) return setFailed(true);
        const hls = new Hls();
        hls.on(Hls.Events.ERROR, (_e, d) => d.fatal && setFailed(true));
        hls.loadSource(playback.hls_url);
        hls.attachMedia(el);
        destroy = () => hls.destroy();
      });
    }
    return () => {
      cancelled = true;
      el.removeEventListener("loadedmetadata", seek);
      destroy?.();
      el.removeAttribute("src");
      el.load();
    };
  }, [playback.hls_url, startMs]);
  return (
    <div className="ad-player">
      <video ref={ref} poster={playback.thumbnail_url} aria-label={label} controls muted playsInline preload="metadata" onError={() => setFailed(true)} />
      {failed ? <p className="ad-player-note">This video could not be played here.</p> : null}
    </div>
  );
}
