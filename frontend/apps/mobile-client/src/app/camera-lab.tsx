import { useLocalSearchParams } from "expo-router";
import { useEffect, useRef, useState } from "react";
import { StyleSheet, Text, View } from "react-native";
import { CameraStage } from "../components/CameraStage";
import { LiveStage, liveFromPhone, type LiveHandle } from "../components/LiveStage";
import { Screen } from "../components/ui";
import { config } from "../lib/config";
import { cleanLook, describeLook, type Look } from "../lib/look";
import { color, font } from "../lib/theme";

// Test builds only: the live camera look without signing in, so the CI
// emulator run (android.yml) can open loop://camera-lab?filter=noir&...
// and screenshot each look. With live=1 it shows the phone's LIVE camera
// (LiveStage) instead, and with publish=<rtmp url>&key=<name> it streams
// it, so CI can check what viewers would get. Release builds show nothing.
export default function CameraLab() {
  const q = useLocalSearchParams<{ filter?: string; strength?: string; smooth?: string; brighten?: string; slim?: string; effect?: string; mask?: string; facing?: string; live?: string; publish?: string; key?: string }>();
  const stage = useRef<LiveHandle>(null);
  const started = useRef<string | null>(null);
  const [state, setState] = useState("starting");
  const [ready, setReady] = useState(false);
  useEffect(() => {
    const target = q.publish ? `${q.publish}/${q.key ?? "lab"}` : null;
    if (!ready || !target || started.current === target) return;
    started.current = target;
    stage.current?.publish(q.publish!, q.key ?? "lab").catch((e: unknown) => setState(`failed: ${String(e)}`));
  }, [ready, q.publish, q.key]);
  if (!config.previewData) return <Screen>{null}</Screen>;
  const num = (v?: string) => (v === undefined ? undefined : Number(v));
  const look: Look = cleanLook({ filter: q.filter, strength: num(q.strength), smooth: num(q.smooth), brighten: num(q.brighten), slim: num(q.slim), effect: q.effect, mask: q.mask });
  const facing = q.facing === "front" ? "front" : "back";
  if (q.live === "1") {
    return (
      <Screen style={{ backgroundColor: "#000" }}>
        <LiveStage
          ref={stage}
          facing={facing}
          look={look}
          label="LIVE LAB"
          onStatus={(s, detail) => {
            setState(detail ? `${s}: ${detail}` : s);
            if (s === "previewing" || s === "camera") setReady(true);
          }}
        >
          <View style={styles.tag} testID="camera-lab-look">
            <Text style={styles.text}>{`${describeLook(look) || "No look"} · LIVE ${liveFromPhone ? state : "unavailable"}`}</Text>
          </View>
        </LiveStage>
      </Screen>
    );
  }
  return (
    <Screen style={{ backgroundColor: "#000" }}>
      <CameraStage facing={facing} look={look} label="CAMERA LAB">
        <View style={styles.tag} testID="camera-lab-look">
          <Text style={styles.text}>{describeLook(look) || "No look"}</Text>
        </View>
      </CameraStage>
    </Screen>
  );
}

const styles = StyleSheet.create({
  tag: { position: "absolute", left: 12, top: 40, backgroundColor: "rgba(15,14,13,0.7)", borderRadius: 999, paddingHorizontal: 12, paddingVertical: 6 },
  text: { fontFamily: font.uiBold, fontSize: 13, color: color.text },
});
