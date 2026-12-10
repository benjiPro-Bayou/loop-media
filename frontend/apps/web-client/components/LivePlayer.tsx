"use client";
import { Icon } from "@loop/ui";
import { useEffect, useRef, useState } from "react";

// Low-latency HLS player for a LIVE stream (ADR 0020): hls.js in
// low-latency mode, native HLS where there is no Media Source Extensions. Starts muted so
// autoplay is allowed; the buttons toggle sound and fullscreen.
export function LivePlayer({ url, label }: { url: string; label: string }) {
  const ref = useRef<HTMLVideoElement>(null);
  const [muted, setMuted] = useState(true);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    setFailed(false);
    let destroy: (() => void) | undefined;
    let cancelled = false;
    // hls.js wherever Media Source Extensions exist: browsers' built-in
    // HLS (Chrome's newer one in particular) does not reliably play
    // low-latency HLS. Native HLS is the fallback (iOS Safari).
    void import("hls.js").then(({ default: Hls }) => {
      if (cancelled) return;
      if (!Hls.isSupported()) {
        if (el.canPlayType("application/vnd.apple.mpegurl")) el.src = url;
        else setFailed(true);
        return;
      }
      const hls = new Hls({ lowLatencyMode: true });
      hls.on(Hls.Events.ERROR, (_e, d) => d.fatal && setFailed(true));
      hls.loadSource(url);
      hls.attachMedia(el);
      destroy = () => hls.destroy();
    });
    return () => {
      cancelled = true;
      destroy?.();
      el.removeAttribute("src");
      el.load();
    };
  }, [url]);
  return (
    <>
      <video ref={ref} className="live-video" aria-label={label} autoPlay muted={muted} playsInline onError={() => setFailed(true)} />
      {failed ? <span className="player-note">This stream could not be played.</span> : null}
      <div className="live-controls">
        <button type="button" className="player-btn" onClick={() => setMuted((m) => !m)} aria-label={muted ? "Unmute" : "Mute"} aria-pressed={!muted}>
          <Icon name={muted ? "volume_off" : "volume_up"} />
        </button>
        <button type="button" className="player-btn" aria-label="Full screen" onClick={() => void ref.current?.parentElement?.requestFullscreen?.().catch(() => undefined)}>
          <Icon name="fullscreen" />
        </button>
      </div>
    </>
  );
}
