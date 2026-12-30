import { unwrap, type Video } from "@loop/api-client";
import type { CameraType } from "expo-camera";
import { router, useLocalSearchParams } from "expo-router";
import { useVideoPlayer, VideoView } from "expo-video";
import { useEffect, useRef, useState } from "react";
import { Platform, Pressable, StyleSheet, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { CameraStage, type CameraHandle } from "../../components/CameraStage";
import { IconButton, goBack, kit } from "../../components/kit";
import { LookPanel, type LookTab } from "../../components/LookPanel";
import { Icon, Notice, Screen, type IconName } from "../../components/ui";
import { useApi } from "../../lib/api";
import { setCreation, useCreation } from "../../lib/creation";
import { cleanLook, isNeutral } from "../../lib/look";
import { streamSource } from "../../lib/videoSource";
import { color, font, radius } from "../../lib/theme";

// Screen 19 Duet and Stitch. Records your side with the camera while the
// original plays next to it; the media pipeline joins the two after
// upload (ADR 0047), in the layout picked here. A Stitch plays the first
// seconds of the original, then your clip. Your side shows the camera
// look live (filters, beauty, effects; ADR 0039) and the published video
// carries it.
const LAYOUTS: { n: string; i: IconName; v?: "side" | "stack" | "react" }[] = [
  { n: "Side by side", i: "view-column", v: "side" },
  { n: "Top / bottom", i: "view-agenda", v: "stack" },
  { n: "React", i: "picture-in-picture", v: "react" },
  { n: "Swap", i: "swap-horiz" },
];
const STITCH_SECONDS = [1, 2, 3, 4, 5];

// The original, muted while you record a Duet (your mic would pick it
// up); it restarts with each take so the two line up when joined.
function Original({ video, playing, clipMs }: { video: Video | null; playing: boolean; clipMs?: number }) {
  const player = useVideoPlayer(video?.playback ? streamSource(video.playback.hls_url) : null, (p) => {
    p.loop = true;
    p.muted = true;
  });
  useEffect(() => {
    if (!video?.playback) return;
    player.currentTime = 0;
    if (playing || clipMs) player.play();
    else player.pause();
  }, [playing, clipMs, player, video]);
  useEffect(() => {
    if (!clipMs) return;
    const t = setInterval(() => {
      if (player.currentTime * 1000 >= clipMs) player.currentTime = 0;
    }, 100);
    return () => clearInterval(t);
  }, [clipMs, player]);
  if (!video?.playback) return null;
  return <VideoView player={player} style={StyleSheet.absoluteFill} contentFit="cover" nativeControls={false} />;
}

export default function Duet() {
  const p = useLocalSearchParams<{ video?: string; creator?: string; mode?: string }>();
  const { api } = useApi();
  const [original, setOriginal] = useState<Video | null>(null);
  const [stitchS, setStitchS] = useState(5);
  const insets = useSafeAreaInsets();
  const cam = useRef<CameraHandle>(null);
  const { look } = useCreation();
  const [panel, setPanel] = useState<LookTab | null>(null);
  const [mode, setMode] = useState(p.mode === "Stitch" ? "Stitch" : "Duet");
  const [layout, setLayout] = useState("Side by side");
  const [swap, setSwap] = useState(false);
  const [facing, setFacing] = useState<CameraType>("front");
  const [mic, setMic] = useState(true);
  const [recording, setRecording] = useState(false);
  const [note, setNote] = useState<string | null>(null);
  const vertical = layout === "Top / bottom";
  const stitch = mode === "Stitch";

  useEffect(() => {
    if (!p.video) return;
    api
      .GET("/videos/{video_id}", { params: { path: { video_id: p.video } } })
      .then(unwrap)
      .then(setOriginal)
      .catch(() => setNote("This video is no longer available."));
  }, [api, p.video]);
  const blocked = original && original.allow_duet === false ? `@${p.creator ?? "The creator"} turned off Duet and Stitch for this video.` : null;

  async function record() {
    if (recording) return cam.current?.stop();
    if (blocked) return setNote(blocked);
    if (Platform.OS === "web") return setNote("Recording works in the phone app.");
    if (!cam.current) return setNote("Allow camera access to record.");
    setPanel(null);
    setRecording(true);
    try {
      const uri = await cam.current.record({ maxDuration: 60 });
      if (uri) {
        const join = LAYOUTS.find((l) => l.n === layout)?.v ?? "side";
        setCreation({
          uri,
          kind: "video",
          edit: {},
          look: cleanLook(look),
          remix: p.video
            ? stitch
              ? { video_id: p.video, kind: "stitch", stitch_ms: stitchS * 1000, by: p.creator }
              : { video_id: p.video, kind: "duet", layout: join, swap, by: p.creator }
            : null,
        });
        router.push("/edit");
      }
    } catch (e) {
      setNote((e as Error).message);
    } finally {
      setRecording(false);
    }
  }

  const mine = <CameraStage key="me" ref={cam} facing={facing} mute={!mic} look={look} label="YOUR CAMERA" style={styles.half} />;
  const theirs = (
    <View key="them" style={[styles.half, styles.original]}>
      <Original video={original} playing={recording} />
      <Text style={kit.overlayLabel}>ORIGINAL VIDEO</Text>
      {p.creator ? <Text style={styles.by}>@{p.creator}</Text> : null}
    </View>
  );
  return (
    <Screen style={{ backgroundColor: "#000" }}>
      <View style={[styles.stage, { flexDirection: vertical ? "column" : "row" }]}>
        {stitch ? (
          <>
            {mine}
            <View style={styles.pip}>
              <Original video={original} playing={false} clipMs={stitchS * 1000} />
              <Text style={kit.overlayLabel}>FIRST {stitchS} S</Text>
            </View>
          </>
        ) : layout === "React" ? (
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
          <View style={{ flexDirection: "row" }}>
            <IconButton icon="auto-awesome" label="Filters and effects" tint={isNeutral(look) ? color.text : color.accent} onPress={() => setPanel((p) => (p ? null : "Filters"))} />
            <IconButton icon="flip-camera-ios" label="Flip camera" onPress={() => setFacing((f) => (f === "front" ? "back" : "front"))} />
          </View>
        </View>
        {note ? (
          <View style={styles.note}>
            <Notice tone="ok" title={note} />
          </View>
        ) : null}
        {panel ? <LookPanel look={look} onChange={(l) => setCreation({ look: l })} tab={panel} onTab={setPanel} onClose={() => setPanel(null)} /> : null}
      </View>
      <View style={[styles.bottom, { paddingBottom: Math.max(insets.bottom, 10) }]}>
        {stitch ? (
          <View style={styles.layouts} accessibilityLabel="Stitch length">
            {STITCH_SECONDS.map((n) => (
              <Pressable key={n} onPress={() => setStitchS(n)} accessibilityRole="button" accessibilityState={{ selected: n === stitchS }} accessibilityLabel={`Use the first ${n} seconds`} style={[styles.layout, n === stitchS && { backgroundColor: color.surface3 }]}>
                <Text style={styles.layoutText}>{n} s</Text>
              </Pressable>
            ))}
          </View>
        ) : (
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
        )}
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
  original: { backgroundColor: color.surface2, alignItems: "center", justifyContent: "center", borderLeftWidth: 1, borderLeftColor: "#000", overflow: "hidden" },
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
