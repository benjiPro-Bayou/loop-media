import { useEvent } from "expo";
import { useVideoPlayer, VideoView } from "expo-video";
import { useEffect } from "react";
import { StyleSheet, Text, View } from "react-native";
import { color, font, radius } from "../lib/theme";
import { Chip, SmallButton } from "./kit";

// Cover frame picker for the Post screen (ADR 0045): the clip stays paused
// on the chosen moment; the media pipeline cuts the thumbnail at the same
// time, so no image is uploaded.
const MARKS = [0, 1, 2, 3, 5, 8];

export function CoverPicker({
  uri,
  ms,
  onChange,
}: {
  uri: string;
  ms: number;
  onChange: (ms: number) => void;
}) {
  const player = useVideoPlayer(uri, (p) => {
    p.muted = true;
    p.pause();
  });
  const { status } = useEvent(player, "statusChange", {
    status: player.status,
  });
  const durationMs =
    status === "readyToPlay" ? Math.floor(player.duration * 1000) : 0;
  useEffect(() => {
    if (status === "readyToPlay") player.currentTime = ms / 1000;
  }, [ms, status, player]);
  const last = Math.max(durationMs - 200, 0);
  const set = (v: number) =>
    onChange(Math.max(0, durationMs ? Math.min(v, last) : v));
  return (
    <View style={styles.wrap}>
      <View style={styles.frame}>
        <VideoView
          player={player}
          style={StyleSheet.absoluteFill}
          contentFit="cover"
          nativeControls={false}
          accessibilityLabel="Cover frame"
        />
      </View>
      <View style={styles.side}>
        <Text style={styles.at} accessibilityLiveRegion="polite">
          Cover at {(ms / 1000).toFixed(1)} s
        </Text>
        <View style={styles.chips}>
          {MARKS.filter((s) => !durationMs || s * 1000 <= last).map((s) => (
            <Chip
              key={s}
              label={`${s} s`}
              selected={Math.round(ms / 1000) === s && ms % 1000 === 0}
              onPress={() => set(s * 1000)}
            />
          ))}
        </View>
        <View style={styles.chips}>
          <SmallButton
            label=""
            icon="remove"
            a11yLabel="Earlier frame"
            onPress={() => set(ms - 200)}
          />
          <SmallButton
            label=""
            icon="add"
            a11yLabel="Later frame"
            onPress={() => set(ms + 200)}
          />
        </View>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: {
    flexDirection: "row",
    gap: 14,
    padding: 12,
    backgroundColor: color.surface2,
    borderRadius: radius.md,
  },
  frame: {
    width: 72,
    height: 128,
    borderRadius: radius.sm,
    overflow: "hidden",
    backgroundColor: "#000",
  },
  side: { flex: 1, gap: 10 },
  at: { fontFamily: font.uiBold, fontSize: 14, color: color.text },
  chips: { flexDirection: "row", flexWrap: "wrap", gap: 6 },
});
