import type { CameraType, CameraView } from "expo-camera";
import { router, useLocalSearchParams } from "expo-router";
import { useRef, useState } from "react";
import { Platform, Pressable, StyleSheet, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { CameraStage } from "../../components/CameraStage";
import { IconButton, goBack, kit } from "../../components/kit";
import { Icon, Notice, Screen, type IconName } from "../../components/ui";
import { setCreation } from "../../lib/creation";
import { color, font, radius } from "../../lib/theme";

// Screen 19 Duet and Stitch. Records your side with the camera next to the
// original; combining the two into one video is done by the media
// pipeline (S7), so for now the recorded side goes on to Edit and Post.
const LAYOUTS: { n: string; i: IconName }[] = [
  { n: "Side by side", i: "view-column" },
  { n: "Top / bottom", i: "view-agenda" },
  { n: "React", i: "picture-in-picture" },
  { n: "Swap", i: "swap-horiz" },
];

export default function Duet() {
  const p = useLocalSearchParams<{ creator?: string; mode?: string }>();
  const insets = useSafeAreaInsets();
  const cam = useRef<CameraView>(null);
  const [mode, setMode] = useState(p.mode === "Stitch" ? "Stitch" : "Duet");
  const [layout, setLayout] = useState("Side by side");
  const [swap, setSwap] = useState(false);
  const [facing, setFacing] = useState<CameraType>("front");
  const [mic, setMic] = useState(true);
  const [recording, setRecording] = useState(false);
  const [note, setNote] = useState<string | null>(null);
  const vertical = layout === "Top / bottom";

  async function record() {
    if (recording) return cam.current?.stopRecording();
    if (Platform.OS === "web") return setNote("Recording works in the phone app.");
    if (!cam.current) return setNote("Allow camera access to record.");
    setRecording(true);
    try {
      const r = await cam.current.recordAsync({ maxDuration: 60 });
      if (r?.uri) {
        setCreation({ uri: r.uri });
        router.push("/edit");
      }
    } catch (e) {
      setNote((e as Error).message);
    } finally {
      setRecording(false);
    }
  }

  const mine = <CameraStage key="me" ref={cam} facing={facing} mute={!mic} label="YOUR CAMERA" style={styles.half} />;
  const theirs = (
    <View key="them" style={[styles.half, styles.original]}>
      <Text style={kit.overlayLabel}>ORIGINAL VIDEO</Text>
      {p.creator ? <Text style={styles.by}>@{p.creator}</Text> : null}
    </View>
  );
  return (
    <Screen style={{ backgroundColor: "#000" }}>
      <View style={[styles.stage, { flexDirection: vertical ? "column" : "row" }]}>
        {layout === "React" ? (
          <>
            {theirs}
            <View style={styles.pip}>{mine}</View>
          </>
        ) : swap ? (
          [theirs, mine]
        ) : (
          [mine, theirs]
        )}
        <View style={[styles.top, { paddingTop: insets.top + 6 }]}>
          <IconButton icon="close" label="Close" onPress={() => goBack()} />
          <View style={styles.seg} accessibilityRole="tablist">
            {["Duet", "Stitch"].map((m) => (
              <Pressable key={m} onPress={() => setMode(m)} accessibilityRole="tab" accessibilityState={{ selected: m === mode }} accessibilityLabel={m} style={[styles.segBtn, m === mode && { backgroundColor: color.text }]}>
                <Text style={[styles.segText, { color: m === mode ? color.onAccent : color.text }]}>{m}</Text>
              </Pressable>
            ))}
          </View>
          <IconButton icon="flip-camera-ios" label="Flip camera" onPress={() => setFacing((f) => (f === "front" ? "back" : "front"))} />
        </View>
        {note ? (
          <View style={styles.note}>
            <Notice tone="ok" title={note} />
          </View>
        ) : null}
      </View>
      <View style={[styles.bottom, { paddingBottom: Math.max(insets.bottom, 10) }]}>
        <View style={styles.layouts}>
          {LAYOUTS.map((l) => {
            const on = l.n === "Swap" ? swap : l.n === layout;
            return (
              <Pressable key={l.n} onPress={() => (l.n === "Swap" ? setSwap((s) => !s) : setLayout(l.n))} accessibilityRole="button" accessibilityState={{ selected: on }} accessibilityLabel={l.n} style={[styles.layout, on && { backgroundColor: color.surface3 }]}>
                <Icon name={l.i} size={22} />
                <Text style={styles.layoutText}>{l.n}</Text>
              </Pressable>
            );
          })}
        </View>
        <View style={styles.controls}>
          <Pressable style={styles.side} onPress={() => setMic((m) => !m)} accessibilityRole="button" accessibilityLabel={mic ? "Mic on" : "Mic off"}>
            <Icon name={mic ? "mic" : "mic-off"} />
            <Text style={styles.sideText}>{mic ? "Mic on" : "Mic off"}</Text>
          </Pressable>
          <Pressable onPress={() => void record()} accessibilityRole="button" accessibilityLabel={recording ? "Stop recording" : "Record"} style={styles.recordRing}>
            <View style={[styles.record, recording && { width: 30, height: 30, borderRadius: 6 }]} />
          </Pressable>
          <Pressable style={styles.side} onPress={() => setNote("Timer: use Create for a countdown.")} accessibilityRole="button" accessibilityLabel="Timer">
            <Icon name="timer" />
            <Text style={styles.sideText}>Timer</Text>
          </Pressable>
        </View>
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  stage: { flex: 1 },
  half: { flex: 1 },
  original: { backgroundColor: color.surface2, alignItems: "center", justifyContent: "center", borderLeftWidth: 1, borderLeftColor: "#000" },
  by: { position: "absolute", bottom: 16, fontFamily: font.uiBold, fontSize: 12, color: color.text },
  pip: { position: "absolute", right: 12, bottom: 12, width: "38%", aspectRatio: 0.7, borderRadius: radius.md, overflow: "hidden", borderWidth: 2, borderColor: color.text },
  top: { position: "absolute", left: 0, right: 0, top: 0, flexDirection: "row", justifyContent: "space-between", alignItems: "center", paddingHorizontal: 10 },
  seg: { flexDirection: "row", backgroundColor: "rgba(15,14,13,0.7)", borderRadius: radius.pill, padding: 3 },
  segBtn: { paddingHorizontal: 14, minHeight: 30, justifyContent: "center", borderRadius: radius.pill },
  segText: { fontFamily: font.uiBold, fontSize: 13 },
  note: { position: "absolute", left: 16, right: 16, bottom: 16 },
  bottom: { padding: 12, gap: 14, backgroundColor: "#000" },
  layouts: { flexDirection: "row", gap: 6 },
  layout: { flex: 1, alignItems: "center", gap: 4, paddingVertical: 8, borderRadius: radius.md },
  layoutText: { fontFamily: font.uiMedium, fontSize: 10, color: color.text },
  controls: { flexDirection: "row", alignItems: "center", justifyContent: "space-around" },
  side: { alignItems: "center", gap: 4, width: 64 },
  sideText: { fontFamily: font.uiMedium, fontSize: 11, color: color.text },
  recordRing: { width: 80, height: 80, borderRadius: 40, borderWidth: 5, borderColor: color.text, alignItems: "center", justifyContent: "center" },
  record: { width: 62, height: 62, borderRadius: 31, backgroundColor: color.live },
});
