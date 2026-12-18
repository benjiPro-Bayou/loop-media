import type { CameraType } from "expo-camera";
import * as ImagePicker from "expo-image-picker";
import { router } from "expo-router";
import { useEffect, useRef, useState } from "react";
import { Platform, Pressable, StyleSheet, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { CameraStage, type CameraHandle } from "../../components/CameraStage";
import { IconButton, goBack } from "../../components/kit";
import { LookPanel, type LookTab } from "../../components/LookPanel";
import { SoundsSheet } from "../../components/SoundsSheet";
import { Icon, Notice, Screen, type IconName } from "../../components/ui";
import { setCreation, useCreation } from "../../lib/creation";
import { SPEEDS } from "../../lib/edit";
import { cleanLook, isNeutral } from "../../lib/look";
import { color, font, radius } from "../../lib/theme";

// Screen 09 Create (camera). Records a clip with the phone camera and
// moves to Edit; Upload picks a video from the gallery instead. Beauty,
// Filters and Effects open the look panel: the camera shows the look live
// and the published video carries it (ADR 0039). Speed records normally
// and the media worker plays the clip at the chosen speed (ADR 0046).
// Photo takes a picture with the phone's camera app (or picks one) and
// Text opens the text post composer; both become short videos.
const LENGTHS = [["10m", 600], ["60s", 60], ["15s", 15], ["Photo", 0], ["Text", 0]] as const;
type Length = (typeof LENGTHS)[number][0];

export default function Camera() {
  const insets = useSafeAreaInsets();
  const cam = useRef<CameraHandle>(null);
  const { sound, look } = useCreation();
  const [speed, setSpeed] = useState<(typeof SPEEDS)[number]>(1);
  const [panel, setPanel] = useState<LookTab | null>(null);
  const styled = !isNeutral(look);
  const [facing, setFacing] = useState<CameraType>("back");
  const [torch, setTorch] = useState(false);
  const [timer, setTimer] = useState(false);
  const [length, setLength] = useState<Length>("60s");
  const [recording, setRecording] = useState(false);
  const [countdown, setCountdown] = useState(0);
  const [sounds, setSounds] = useState(false);
  const [note, setNote] = useState<string | null>(null);

  useEffect(() => {
    if (!note) return;
    const t = setTimeout(() => setNote(null), 2600);
    return () => clearTimeout(t);
  }, [note]);

  async function photo() {
    const opts: ImagePicker.ImagePickerOptions = { mediaTypes: ["images"], quality: 0.9, allowsEditing: false };
    let r: ImagePicker.ImagePickerResult;
    if (Platform.OS === "web") r = await ImagePicker.launchImageLibraryAsync(opts);
    else {
      const perm = await ImagePicker.requestCameraPermissionsAsync();
      r = perm.granted ? await ImagePicker.launchCameraAsync(opts) : await ImagePicker.launchImageLibraryAsync(opts);
    }
    const a = r.canceled ? undefined : r.assets[0];
    if (!a) return;
    setCreation({ uri: a.uri, kind: "photo", look: cleanLook(look), edit: {}, remix: null });
    router.push("/edit");
  }
  const tools: { n: string; i: IconName; run: () => void; on?: boolean }[] = [
    { n: "Flip", i: "flip-camera-ios", run: () => setFacing((f) => (f === "back" ? "front" : "back")) },
    { n: speed === 1 ? "Speed" : `${speed}x`, i: "speed", run: () => setSpeed((v) => SPEEDS[(SPEEDS.indexOf(v) + 1) % SPEEDS.length]!), on: speed !== 1 },
    { n: "Beauty", i: "face-retouching-natural", run: () => setPanel((p) => (p === "Beauty" ? null : "Beauty")), on: !!(look.smooth || look.brighten) },
    { n: "Filters", i: "filter-vintage", run: () => setPanel((p) => (p === "Filters" ? null : "Filters")), on: !!look.filter },
    { n: "Timer", i: "timer", run: () => setTimer((t) => !t), on: timer },
    { n: "Flash", i: torch ? "flash-on" : "flash-off", run: () => setTorch((t) => !t), on: torch },
  ];

  async function record() {
    if (recording) {
      cam.current?.stop();
      return;
    }
    if (length === "Photo") return void photo().catch((e: Error) => setNote(e.message));
    if (length === "Text") return router.push("/text-post");
    if (Platform.OS === "web") return setNote("Recording works in the phone app. Use Upload here.");
    if (!cam.current) return setNote("Allow camera access to record.");
    setPanel(null);
    if (timer) {
      for (let s = 3; s > 0; s--) {
        setCountdown(s);
        await new Promise((r) => setTimeout(r, 1000));
      }
      setCountdown(0);
    }
    setRecording(true);
    try {
      const max = LENGTHS.find(([n]) => n === length)![1];
      const uri = await cam.current.record({ maxDuration: max });
      if (uri) {
        setCreation({ uri, kind: "video", look: cleanLook(look), edit: speed === 1 ? {} : { speed }, remix: null });
        router.push("/edit");
      }
    } catch (e) {
      setNote((e as Error).message);
    } finally {
      setRecording(false);
    }
  }

  return (
    <Screen style={{ backgroundColor: "#000" }}>
      <CameraStage ref={cam} facing={facing} torch={torch} look={look} label="CAMERA VIEWFINDER">
        <View style={[styles.top, { paddingTop: insets.top + 6 }]}>
          <IconButton icon="close" label="Close" onPress={() => goBack()} />
          <Pressable style={styles.soundPill} onPress={() => setSounds(true)} accessibilityRole="button" accessibilityLabel={sound ? `Sound: ${sound.t}` : "Add sound"}>
            <Icon name="music-note" size={16} />
            <Text style={styles.soundText} numberOfLines={1}>
              {sound ? `${sound.t} · ${sound.a}` : "Add sound"}
            </Text>
          </Pressable>
          <View style={{ width: 40 }} />
        </View>
        <View style={[styles.tools, { top: insets.top + 64 }]}>
          {tools.map((t) => (
            <Pressable key={t.n} onPress={t.run} accessibilityRole="button" accessibilityLabel={t.n} accessibilityState={t.on !== undefined ? { selected: t.on } : undefined} style={styles.tool}>
              <Icon name={t.i} size={26} tint={t.on ? color.accent : color.text} />
              <Text style={styles.toolText}>{t.n}</Text>
            </Pressable>
          ))}
        </View>
        {countdown ? <Text style={styles.countdown}>{countdown}</Text> : null}
        {note ? (
          <View style={styles.note}>
            <Notice tone="ok" title={note} />
          </View>
        ) : null}
        {panel ? <LookPanel look={look} onChange={(l) => setCreation({ look: l })} tab={panel} onTab={setPanel} onClose={() => setPanel(null)} /> : null}
      </CameraStage>
      <View style={[styles.bottom, { paddingBottom: Math.max(insets.bottom, 10) }]}>
        <View style={styles.lengths} accessibilityRole="tablist">
          {LENGTHS.map(([n]) => (
            <Pressable key={n} onPress={() => setLength(n)} accessibilityRole="tab" accessibilityState={{ selected: n === length }} accessibilityLabel={n} style={styles.lengthBtn} disabled={recording}>
              <Text style={[styles.length, n === length && { color: color.text, fontFamily: font.uiBold }]}>{n}</Text>
            </Pressable>
          ))}
        </View>
        <View style={styles.controls}>
          <Pressable style={styles.side} onPress={() => setPanel((p) => (p === "Effects" ? null : "Effects"))} accessibilityRole="button" accessibilityLabel="Effects" accessibilityState={{ selected: panel === "Effects" }}>
            <View style={[styles.sideBox, styled && { borderColor: color.accent }]}>
              <Icon name="auto-awesome" size={20} tint={look.effect ? color.accent : color.text} />
            </View>
            <Text style={styles.sideText}>Effects</Text>
          </Pressable>
          <Pressable onPress={() => void record()} accessibilityRole="button" accessibilityLabel={recording ? "Stop recording" : "Record"} style={styles.recordRing}>
            <View style={[styles.record, recording && styles.recordOn]} />
          </Pressable>
          <Pressable style={styles.side} onPress={() => router.push("/post")} accessibilityRole="button" accessibilityLabel="Upload">
            <View style={styles.sideBox} />
            <Text style={styles.sideText}>Upload</Text>
          </Pressable>
        </View>
        <View style={styles.modes}>
          <Pressable onPress={() => router.replace("/post")} accessibilityRole="button" accessibilityLabel="Post" hitSlop={8}>
            <Text style={styles.mode}>POST</Text>
          </Pressable>
          <Text style={[styles.mode, { color: color.text }]}>CREATE</Text>
          <Pressable onPress={() => router.replace("/go-live")} accessibilityRole="button" accessibilityLabel="LIVE" hitSlop={8}>
            <Text style={styles.mode}>LIVE</Text>
          </Pressable>
        </View>
      </View>
      <SoundsSheet visible={sounds} onClose={() => setSounds(false)} />
    </Screen>
  );
}

const styles = StyleSheet.create({
  top: { position: "absolute", left: 0, right: 0, top: 0, flexDirection: "row", alignItems: "center", justifyContent: "space-between", paddingHorizontal: 10 },
  soundPill: { flexDirection: "row", alignItems: "center", gap: 6, backgroundColor: "rgba(15,14,13,0.7)", borderRadius: radius.pill, paddingHorizontal: 14, minHeight: 34, maxWidth: 220 },
  soundText: { fontFamily: font.uiBold, fontSize: 13, color: color.text },
  tools: { position: "absolute", right: 10, gap: 14, alignItems: "center" },
  tool: { alignItems: "center", gap: 2, minWidth: 48, minHeight: 44 },
  toolText: { fontFamily: font.uiMedium, fontSize: 10, color: color.text },
  countdown: { position: "absolute", alignSelf: "center", top: "40%", fontFamily: font.display, fontSize: 96, color: color.text },
  note: { position: "absolute", left: 16, right: 16, bottom: 16 },
  bottom: { backgroundColor: "#000", paddingTop: 10, gap: 12 },
  lengths: { flexDirection: "row", justifyContent: "center", gap: 6 },
  lengthBtn: { paddingHorizontal: 8, minHeight: 32, justifyContent: "center" },
  length: { fontFamily: font.uiMedium, fontSize: 13, color: color.muted },
  controls: { flexDirection: "row", alignItems: "center", justifyContent: "space-around" },
  side: { alignItems: "center", gap: 4, width: 64 },
  sideBox: { width: 36, height: 36, borderRadius: 8, borderWidth: 2, borderColor: color.text, alignItems: "center", justifyContent: "center" },
  sideText: { fontFamily: font.uiMedium, fontSize: 11, color: color.text },
  recordRing: { width: 80, height: 80, borderRadius: 40, borderWidth: 5, borderColor: color.text, alignItems: "center", justifyContent: "center" },
  record: { width: 62, height: 62, borderRadius: 31, backgroundColor: color.live },
  recordOn: { width: 30, height: 30, borderRadius: 6 },
  modes: { flexDirection: "row", justifyContent: "center", gap: 22 },
  mode: { fontFamily: font.uiBold, fontSize: 12, color: color.muted, letterSpacing: 0.5 },
});
