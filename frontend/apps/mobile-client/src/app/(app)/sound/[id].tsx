import { router, useLocalSearchParams } from "expo-router";
import { useState } from "react";
import { ActivityIndicator, ScrollView, StyleSheet, Text, View } from "react-native";
import { Empty, Header, IconButton, Tile } from "../../../components/kit";
import { useSoundPreview } from "../../../components/SoundRow";
import { Button, Icon, Screen } from "../../../components/ui";
import { setCreation } from "../../../lib/creation";
import { clock, setWatchList, useSound, useSoundVideos } from "../../../lib/discover";
import { color, font, radius } from "../../../lib/theme";
import { compact } from "../../../lib/videos";

// A sound's page (ADR 0041): preview, how many videos use it, their grid,
// and "Use this sound", which opens the camera with it picked.
export default function SoundPage() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const sound = useSound(id);
  const videos = useSoundVideos(id);
  const [playing, setPlaying] = useState(false);
  const s = sound.data;
  useSoundPreview(s?.audio_url, playing);
  return (
    <Screen>
      <Header title="Sound" />
      {sound.loading && !s ? (
        <ActivityIndicator accessibilityLabel="Loading" color={color.muted} style={{ marginTop: 32 }} />
      ) : !s ? (
        <Empty icon="music-off" title="This sound isn’t available" detail="Its video may have been removed." />
      ) : (
        <ScrollView contentContainerStyle={{ paddingBottom: 32 }}>
          <View style={styles.head}>
            <IconButton icon={playing ? "pause" : "play-arrow"} label={playing ? "Pause the sound" : "Play the sound"} size={32} style={styles.play} onPress={() => setPlaying((p) => !p)} />
            <View style={{ flex: 1, gap: 4 }}>
              <Text style={styles.title}>{s.title}</Text>
              <Text style={styles.meta}>
                {clock(s.duration_ms)} · {compact(s.video_count)} {s.video_count === 1 ? "video" : "videos"}
              </Text>
            </View>
          </View>
          <View style={{ paddingHorizontal: 14, paddingBottom: 14 }}>
            <Button
              label="Use this sound"
              icon="videocam"
              onPress={() => {
                setPlaying(false);
                setCreation({ sound: { id: s.id, t: s.title, a: "" } });
                router.push("/camera");
              }}
            />
          </View>
          <View style={styles.grid}>
            {videos.data.map((v, i) => (
              <Tile
                key={v.id}
                style={styles.cell}
                cover={v.playback?.thumbnail_url}
                a11y={v.caption || "Video"}
                pinned={v.id === s.source_video_id}
                onPress={() => {
                  setPlaying(false);
                  setWatchList(videos.data, i);
                  router.push("/watch");
                }}
              />
            ))}
          </View>
          {!videos.loading && videos.data.length === 0 ? <Empty icon="video-library" title="No videos yet" /> : null}
          <View style={styles.note}>
            <Icon name="info-outline" size={16} tint={color.muted} />
            <Text style={styles.meta}>“Pinned” marks the video the sound comes from.</Text>
          </View>
        </ScrollView>
      )}
    </Screen>
  );
}

const styles = StyleSheet.create({
  play: { width: 72, height: 72, borderRadius: radius.md, backgroundColor: color.surface3, alignItems: "center", justifyContent: "center" },
  head: { flexDirection: "row", alignItems: "center", gap: 14, padding: 14 },
  title: { fontFamily: font.display, fontSize: 20, color: color.text },
  meta: { fontFamily: font.ui, fontSize: 12, color: color.muted },
  grid: { flexDirection: "row", flexWrap: "wrap", columnGap: "0.5%", rowGap: 2 },
  cell: { width: "33%", aspectRatio: 0.75, borderRadius: radius.sm },
  note: { flexDirection: "row", gap: 6, alignItems: "center", padding: 14 },
});
