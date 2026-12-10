import type { Schemas } from "@loop/api-client";
import { useEffect, useRef, useState } from "react";

// HLS preview of an ad creative: native HLS where the browser has it,
// hls.js otherwise. Muted with controls (copied from the admin portal).
export function Player({ playback, label }: { playback: Schemas["Playback"]; label: string }) {
  const ref = useRef<HTMLVideoElement>(null);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    let destroy: (() => void) | undefined;
    let cancelled = false;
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
      destroy?.();
      el.removeAttribute("src");
      el.load();
    };
  }, [playback.hls_url]);
  return (
    <div className="bp-player">
      <video ref={ref} poster={playback.thumbnail_url} aria-label={label} controls muted playsInline preload="metadata" onError={() => setFailed(true)} />
      {failed ? <p className="bp-player-note">This video could not be played here.</p> : null}
    </div>
  );
}
