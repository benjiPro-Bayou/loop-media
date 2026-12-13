import { useLocalSearchParams } from "expo-router";
import { StyleSheet, Text, View } from "react-native";
import { CameraStage } from "../components/CameraStage";
import { Screen } from "../components/ui";
import { config } from "../lib/config";
import { cleanLook, describeLook, type Look } from "../lib/look";
import { color, font } from "../lib/theme";

// Test builds only: the live camera look without signing in, so the CI
// emulator run (android.yml) can open loop://camera-lab?filter=noir&...
// and screenshot each look. Release builds show nothing here.
export default function CameraLab() {
  const q = useLocalSearchParams<{ filter?: string; strength?: string; smooth?: string; brighten?: string; slim?: string; effect?: string; facing?: string }>();
  if (!config.previewData) return <Screen>{null}</Screen>;
  const num = (v?: string) => (v === undefined ? undefined : Number(v));
  const look: Look = cleanLook({ filter: q.filter, strength: num(q.strength), smooth: num(q.smooth), brighten: num(q.brighten), slim: num(q.slim), effect: q.effect });
  return (
    <Screen style={{ backgroundColor: "#000" }}>
      <CameraStage facing={q.facing === "front" ? "front" : "back"} look={look} label="CAMERA LAB">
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
