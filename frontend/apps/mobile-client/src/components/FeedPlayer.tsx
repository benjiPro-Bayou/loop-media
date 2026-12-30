import type { Video } from "@loop/api-client";
import { useEvent } from "expo";
import { useVideoPlayer, VideoView } from "expo-video";
import { useEffect, useRef } from "react";
import { Image, StyleSheet, Text, View } from "react-native";
import { color } from "../lib/theme";
import { usePlaybackSpeed } from "../lib/playback";
import { recordVideoStart } from "../lib/videoStart";
import { streamSource } from "../lib/videoSource";
import { Icon } from "./ui";

type Playback = NonNullable<Video["playback"]>;

// The feed's HLS player. Only the slide on screen plays; the others hold
// their thumbnail and a paused player, so scrolling never stacks audio.
// `paused` is the viewer's own tap-to-pause on the visible slide.
export function FeedPlayer({ videoId, playback, active, paused }: { videoId: string; playback: Playback; active: boolean; paused: boolean }) {
  const player = useVideoPlayer(streamSource(playback.hls_url), (p) => {
    p.loop = true;
  });
  const { status } = useEvent(player, "statusChange", { status: player.status });
  const { isPlaying } = useEvent(player, "playingChange", { isPlaying: player.playing });
  // Video start time (ADR 0055): from coming on screen to playing.
  const shownAt = useRef<number | null>(null);
  useEffect(() => {
    shownAt.current = active ? Date.now() : null;
  }, [active]);
  useEffect(() => {
    if (isPlaying && shownAt.current !== null) {
      recordVideoStart(videoId, Date.now() - shownAt.current);
      shownAt.current = null;
    }
  }, [isPlaying, videoId]);

  const speed = usePlaybackSpeed();
  useEffect(() => {
    // A new source starts at normal speed again.
    player.playbackRate = speed;
  }, [player, speed, status]);

  useEffect(() => {
    if (active && !paused) player.play();
    else player.pause();
  }, [active, paused, player]);

  return (
    <View style={StyleSheet.absoluteFill} pointerEvents="none">
      <Image source={{ uri: playback.thumbnail_url }} style={StyleSheet.absoluteFill} resizeMode="cover" accessibilityIgnoresInvertColors />
      {active ? <VideoView player={player} style={StyleSheet.absoluteFill} contentFit="cover" nativeControls={false} /> : null}
      {status === "error" ? (
        <View style={styles.center}>
          <Text style={styles.note}>This video could not be played.</Text>
        </View>
      ) : active && paused ? (
        <View style={styles.center} accessibilityElementsHidden importantForAccessibility="no-hide-descendants">
          <View style={styles.pausedBadge}>
            <Icon name="play-arrow" size={44} />
          </View>
        </View>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  center: { position: "absolute", top: 0, left: 0, right: 0, bottom: 0, alignItems: "center", justifyContent: "center" },
  note: { color: color.text2, fontSize: 14, backgroundColor: "rgba(0,0,0,0.6)", padding: 12, borderRadius: 8 },
  pausedBadge: { width: 76, height: 76, borderRadius: 38, backgroundColor: "rgba(0,0,0,0.4)", alignItems: "center", justifyContent: "center" },
});
