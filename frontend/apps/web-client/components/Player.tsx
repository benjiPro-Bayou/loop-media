"use client";
import type { Playback } from "@loop/api-client";
import { Icon } from "@loop/ui";
import { useEffect, useRef, useState } from "react";
import { recordVideoStart } from "@/lib/videoStart";

// Playback speed stays the same from one video to the next (ADR 0067).
const SPEEDS = [0.5, 1, 1.5, 2];
let lastSpeed = 1;

// HLS player for a published video. Browsers with native HLS (Safari, and
// Chrome on Android) play the master playlist directly; others use hls.js on
// Media Source Extensions, loaded only when needed. Starts muted so autoplay
// is allowed; the buttons toggle pause and sound.
export function Player({ videoId, playback, label }: { videoId?: string; playback: Playback; label: string }) {
  const ref = useRef<HTMLVideoElement>(null);
  // Video start time (ADR 0055): from loading to the first frame playing.
  const loadedAt = useRef<number | null>(null);
  const [paused, setPaused] = useState(false);
  const [muted, setMuted] = useState(true);
  const [speed, setSpeed] = useState(lastSpeed);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    setFailed(false);
    loadedAt.current = performance.now();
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

  useEffect(() => {
    lastSpeed = speed;
    const el = ref.current;
    if (!el) return;
    // Loading a source sets playbackRate back to the default rate.
    el.defaultPlaybackRate = speed;
    el.playbackRate = speed;
  }, [speed]);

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
        onPlaying={() => {
          if (videoId && loadedAt.current !== null) recordVideoStart(videoId, performance.now() - loadedAt.current);
          loadedAt.current = null;
        }}
        onPause={() => setPaused(true)}
        onError={() => setFailed(true)}
        onClick={toggle}
      />
      {failed ? <span className="player-note">This video could not be played.</span> : null}
      <div className="player-controls">
        <button type="button" className="player-btn" onClick={toggle} aria-label={paused ? "Play" : "Pause"}>
          <Icon name={paused ? "play_arrow" : "pause"} />
        </button>
        <button type="button" className="player-btn player-speed" onClick={() => setSpeed((s) => SPEEDS[(SPEEDS.indexOf(s) + 1) % SPEEDS.length]!)} aria-label={`Playback speed, ${speed}×`}>
          {speed}×
        </button>
        <button type="button" className="player-btn" onClick={() => setMuted((m) => !m)} aria-label={muted ? "Unmute" : "Mute"} aria-pressed={!muted}>
          <Icon name={muted ? "volume_off" : "volume_up"} />
        </button>
      </div>
    </>
  );
}
