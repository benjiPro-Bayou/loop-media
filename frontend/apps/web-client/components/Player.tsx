"use client";
import type { Playback } from "@loop/api-client";
import { Icon } from "@loop/ui";
import { useEffect, useRef, useState } from "react";

// HLS player for a published video. Browsers with native HLS (Safari, and
// Chrome on Android) play the master playlist directly; others use hls.js on
// Media Source Extensions, loaded only when needed. Starts muted so autoplay
// is allowed; the buttons toggle pause and sound.
export function Player({ playback, label }: { playback: Playback; label: string }) {
  const ref = useRef<HTMLVideoElement>(null);
  const [paused, setPaused] = useState(false);
  const [muted, setMuted] = useState(true);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    setFailed(false);
    let destroy: (() => void) | undefined;
    let cancelled = false;
    if (el.canPlayType("application/vnd.apple.mpegurl")) {
      el.src = playback.hls_url;
    } else {
      void import("hls.js").then(({ default: Hls }) => {
        if (cancelled) return;
        if (!Hls.isSupported()) {
          setFailed(true);
          return;
        }
        const hls = new Hls({ capLevelToPlayerSize: true });
        hls.on(Hls.Events.ERROR, (_e, data) => {
          if (data.fatal) setFailed(true);
        });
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

  const toggle = () => {
    const el = ref.current;
    if (!el) return;
    if (el.paused) void el.play().catch(() => setPaused(true));
    else el.pause();
  };

  return (
    <>
      <video
        ref={ref}
        className="player"
        poster={playback.thumbnail_url}
        aria-label={label}
        autoPlay
        muted={muted}
        loop
        playsInline
        preload="metadata"
        onPlay={() => setPaused(false)}
        onPause={() => setPaused(true)}
        onError={() => setFailed(true)}
        onClick={toggle}
      />
      {failed ? <span className="player-note">This video could not be played.</span> : null}
      <div className="player-controls">
        <button type="button" className="player-btn" onClick={toggle} aria-label={paused ? "Play" : "Pause"}>
          <Icon name={paused ? "play_arrow" : "pause"} />
        </button>
        <button type="button" className="player-btn" onClick={() => setMuted((m) => !m)} aria-label={muted ? "Unmute" : "Mute"} aria-pressed={!muted}>
          <Icon name={muted ? "volume_off" : "volume_up"} />
        </button>
      </div>
    </>
  );
}
