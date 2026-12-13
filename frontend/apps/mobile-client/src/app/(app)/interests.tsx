import { router } from "expo-router";
import { useEffect, useState } from "react";
import { Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Chip } from "../../components/kit";
import { Button, Screen } from "../../components/ui";
import { interests } from "../../lib/preview";
import { useSettings } from "../../lib/settings";
import { color, font } from "../../lib/theme";

// Screen 03 Interests, shown after sign-up. The picks are stored with the
// account's settings (ADR 0042) to seed the feed's ranking.
export default function Interests() {
  const insets = useSafeAreaInsets();
  const { settings, loaded, update } = useSettings();
  const [picked, setPicked] = useState<string[]>([]);
  const lower = settings.interests.join(",");
  useEffect(() => setPicked(interests.filter((l) => settings.interests.includes(l.toLowerCase()))), [loaded, lower]); // eslint-disable-line react-hooks/exhaustive-deps
  const toggle = (l: string) => setPicked((p) => (p.includes(l) ? p.filter((x) => x !== l) : [...p, l]));
  const done = () => {
    update((s) => void (s.interests = picked.map((l) => l.toLowerCase())));
    router.replace("/feed");
  };
  return (
    <Screen style={{ paddingTop: insets.top }}>
      <View style={styles.top}>
        <View style={styles.progress} accessibilityRole="image" accessibilityLabel="Step 2 of 3">
          <View style={[styles.seg, { backgroundColor: color.text }]} />
          <View style={[styles.seg, { backgroundColor: color.text }]} />
          <View style={[styles.seg, { backgroundColor: color.line2 }]} />
        </View>
        <Pressable onPress={() => router.replace("/feed")} accessibilityRole="button" accessibilityLabel="Skip" hitSlop={10}>
          <Text style={styles.skip}>Skip</Text>
        </Pressable>
      </View>
      <ScrollView contentContainerStyle={styles.body}>
        <Text style={styles.h1} accessibilityRole="header">
          What do you want to see?
        </Text>
        <Text style={styles.sub}>Pick 3 or more. This shapes your first feed.</Text>
        <View style={styles.grid}>
          {interests.map((l) => (
            <Chip key={l} label={l} selected={picked.includes(l)} onPress={() => toggle(l)} style={[styles.chip, picked.includes(l) && { backgroundColor: color.accent }]} />
          ))}
        </View>
      </ScrollView>
      <View style={[styles.footer, { paddingBottom: Math.max(insets.bottom, 16) }]}>
        <Button label={`Continue · ${picked.length} selected`} onPress={done} disabled={picked.length < 3} />
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  top: { flexDirection: "row", alignItems: "center", justifyContent: "space-between", paddingHorizontal: 24, height: 52 },
  progress: { flexDirection: "row", gap: 4 },
  seg: { width: 22, height: 3, borderRadius: 2 },
  skip: { fontFamily: font.uiMedium, fontSize: 13, color: color.muted },
  body: { paddingHorizontal: 24, paddingTop: 12, gap: 8 },
  h1: { fontFamily: font.display, fontSize: 28, lineHeight: 32, color: color.text },
  sub: { fontFamily: font.ui, fontSize: 14, color: color.muted, marginBottom: 16 },
  grid: { flexDirection: "row", flexWrap: "wrap", gap: 10 },
  chip: { minHeight: 44, paddingHorizontal: 18 },
  footer: { paddingHorizontal: 24, paddingTop: 8 },
});
