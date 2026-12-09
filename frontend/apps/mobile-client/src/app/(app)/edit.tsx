import { router } from "expo-router";
import { useVideoPlayer, VideoView } from "expo-video";
import { useEffect, useState } from "react";
import { Pressable, StyleSheet, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { IconButton, goBack, kit } from "../../components/kit";
import { SoundsSheet } from "../../components/SoundsSheet";
import { Button, Icon, Notice, Screen, type IconName } from "../../components/ui";
import { useCreation } from "../../lib/creation";
import { color, font, radius } from "../../lib/theme";

// Screen 10 Edit: plays back the recorded clip with the chosen sound and
// the editing tools. Text, stickers, effects, filters, voice, captions and
// trim need the media pipeline's processing (S7) and say so for now.
const TOOLS: { n: string; i: IconName }[] = [
  { n: "Text", i: "title" },
  { n: "Stickers", i: "sticky-note-2" },
  { n: "Effects", i: "auto-awesome" },
  { n: "Filters", i: "filter-vintage" },
  { n: "Voice", i: "graphic-eq" },
  { n: "Captions", i: "closed-caption" },
  { n: "Trim", i: "content-cut" },
];

export default function Edit() {
  const insets = useSafeAreaInsets();
  const { uri, sound } = useCreation();
  const [sounds, setSounds] = useState(false);
  const [note, setNote] = useState<string | null>(null);
  const player = useVideoPlayer(uri ?? null, (p) => {
    p.loop = true;
    p.play();
  });
  useEffect(() => {
    if (!note) return;
    const t = setTimeout(() => setNote(null), 2600);
    return () => clearTimeout(t);
  }, [note]);

  return (
    <Screen style={{ backgroundColor: "#000" }}>
      <View style={styles.stage}>
        {uri ? <VideoView player={player} style={StyleSheet.absoluteFill} contentFit="cover" nativeControls={false} /> : <Text style={[kit.overlayLabel, { alignSelf: "center" }]}>RECORDED CLIP PREVIEW</Text>}
        <View style={[styles.top, { paddingTop: insets.top + 6 }]}>
          <IconButton icon="arrow-back-ios-new" label="Back" size={22} onPress={() => goBack("/camera")} />
          <Pressable style={styles.soundPill} onPress={() => setSounds(true)} accessibilityRole="button" accessibilityLabel={sound ? `Sound: ${sound.t}` : "Add sound"}>
            <Icon name="music-note" size={16} />
            <Text style={styles.soundText} numberOfLines={1}>
              {sound ? `${sound.t} · ${sound.a}` : "Add sound"}
            </Text>
          </Pressable>
          <View style={{ width: 40 }} />
        </View>
        <View style={[styles.tools, { top: insets.top + 64 }]}>
          {TOOLS.map((t) => (
            <Pressable key={t.n} onPress={() => setNote(`${t.n} is coming soon.`)} accessibilityRole="button" accessibilityLabel={t.n} style={styles.tool}>
              <Icon name={t.i} size={24} />
              <Text style={styles.toolText}>{t.n}</Text>
            </Pressable>
          ))}
        </View>
        {note ? (
          <View style={styles.note}>
            <Notice tone="ok" title={note} />
          </View>
        ) : null}
      </View>
      <View style={[styles.bottom, { paddingBottom: Math.max(insets.bottom, 12) }]}>
        <View style={styles.timeline} accessibilityRole="image" accessibilityLabel="Timeline">
          {[0, 1, 2, 3, 4, 5].map((i) => (
            <View key={i} style={[styles.frame, i > 0 && { borderLeftWidth: 1, borderLeftColor: color.line2 }]} />
          ))}
          <View style={styles.playhead} />
        </View>
        <View style={styles.actions}>
          <Pressable style={styles.story} onPress={() => router.push("/post")} accessibilityRole="button" accessibilityLabel="Your story">
            <View style={styles.storyDot} />
            <Text style={styles.storyText}>Your story</Text>
          </Pressable>
          <Button label="Next" onPress={() => router.push("/post")} style={{ flex: 1 }} />
        </View>
      </View>
      <SoundsSheet visible={sounds} onClose={() => setSounds(false)} />
    </Screen>
  );
}

const styles = StyleSheet.create({
  stage: { flex: 1, backgroundColor: color.surface, justifyContent: "center", borderBottomLeftRadius: 16, borderBottomRightRadius: 16, overflow: "hidden" },
  top: { position: "absolute", left: 0, right: 0, top: 0, flexDirection: "row", alignItems: "center", justifyContent: "space-between", paddingHorizontal: 10 },
  soundPill: { flexDirection: "row", alignItems: "center", gap: 6, backgroundColor: "rgba(15,14,13,0.7)", borderRadius: radius.pill, paddingHorizontal: 14, minHeight: 34, maxWidth: 240 },
  soundText: { fontFamily: font.uiBold, fontSize: 13, color: color.text },
  tools: { position: "absolute", right: 10, gap: 12, alignItems: "center" },
  tool: { alignItems: "center", gap: 2, minWidth: 48, minHeight: 44 },
  toolText: { fontFamily: font.uiMedium, fontSize: 10, color: color.text },
  note: { position: "absolute", left: 16, right: 16, bottom: 16 },
  bottom: { padding: 14, gap: 12, backgroundColor: "#000" },
  timeline: { flexDirection: "row", height: 44, borderRadius: radius.sm, borderWidth: 2, borderColor: color.accent, overflow: "hidden" },
  frame: { flex: 1, backgroundColor: color.surface2 },
  playhead: { position: "absolute", left: "34%", top: -4, bottom: -4, width: 2, backgroundColor: color.text },
  actions: { flexDirection: "row", gap: 10 },
  story: { flex: 1, flexDirection: "row", alignItems: "center", justifyContent: "center", gap: 8, backgroundColor: color.surface3, borderRadius: radius.lg, minHeight: 52 },
  storyDot: { width: 20, height: 20, borderRadius: 10, backgroundColor: "#6fd0c9" },
  storyText: { fontFamily: font.uiBold, fontSize: 15, color: color.text },
});
