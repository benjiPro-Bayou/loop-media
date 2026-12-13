import { useEvent } from "expo";
import { useVideoPlayer } from "expo-video";
import { useEffect } from "react";
import { Pressable, StyleSheet, Text, View } from "react-native";
import { clock, type Sound } from "../lib/discover";
import { color, font, radius } from "../lib/theme";
import { compact } from "../lib/videos";
import { Icon } from "./ui";

/**
 * Plays a sound's audio while `playing`. One hidden player; no view is
 * needed for audio.
 */
export function useSoundPreview(url: string | undefined, playing: boolean) {
  const player = useVideoPlayer(url ? { uri: url } : null, (p) => {
    p.loop = true;
  });
  const { status } = useEvent(player, "statusChange", { status: player.status });
  useEffect(() => {
    if (playing && url) player.play();
    else player.pause();
  }, [playing, url, player]);
  return status;
}

/** A sound in a list: tap the cover to preview, the row to open or pick it. */
export function SoundRow({
  sound,
  playing,
  onTogglePlay,
  onPress,
  selected,
  right,
}: {
  sound: Sound;
  playing: boolean;
  onTogglePlay: () => void;
  onPress?: () => void;
  selected?: boolean;
  right?: React.ReactNode;
}) {
  return (
    <View style={[styles.row, selected && { backgroundColor: "#252321" }]}>
      <Pressable
        onPress={onTogglePlay}
        disabled={!sound.audio_url}
        accessibilityRole="button"
        accessibilityLabel={playing ? `Pause ${sound.title}` : `Play ${sound.title}`}
        style={styles.cover}
      >
        <Icon name={playing ? "pause" : "play-arrow"} />
      </Pressable>
      <Pressable style={{ flex: 1 }} onPress={onPress} disabled={!onPress} accessibilityRole={onPress ? "button" : undefined} accessibilityState={onPress ? { selected: !!selected } : undefined}>
        <Text style={styles.t} numberOfLines={1}>
          {sound.title}
        </Text>
        <Text style={styles.a}>
          {clock(sound.duration_ms)} · {compact(sound.video_count)} {sound.video_count === 1 ? "video" : "videos"}
        </Text>
      </Pressable>
      {right}
    </View>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: "row", alignItems: "center", gap: 12, padding: 8, borderRadius: radius.md, minHeight: 56 },
  cover: { width: 52, height: 52, borderRadius: radius.sm, backgroundColor: color.surface3, alignItems: "center", justifyContent: "center" },
  t: { fontFamily: font.uiBold, fontSize: 14, color: color.text },
  a: { fontFamily: font.ui, fontSize: 11, color: color.muted, marginTop: 2 },
});
