import { router, usePathname } from "expo-router";
import { Pressable, StyleSheet, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { color, font, radius } from "../lib/theme";
import { Icon } from "./ui";

// Bottom bar from screen 04. Discover, Inbox and Me wait for their APIs,
// so only Home and Post are shown.
export function TabBar() {
  const path = usePathname();
  const insets = useSafeAreaInsets();
  const home = path === "/feed";
  return (
    <View style={[styles.bar, { paddingBottom: Math.max(insets.bottom, 8) }]} accessibilityLabel="Main">
      <Pressable accessibilityRole="button" accessibilityState={{ selected: home }} accessibilityLabel="Home" style={styles.tab} onPress={() => router.replace("/feed")}>
        <Icon name="home" tint={home ? color.text : color.muted} />
        <Text style={[styles.label, { color: home ? color.text : color.muted }]}>Home</Text>
      </Pressable>
      <Pressable accessibilityRole="button" accessibilityLabel="Post a video" style={styles.tab} onPress={() => router.push("/post")}>
        <View style={styles.add}>
          <Icon name="add" tint={color.onAccent} />
        </View>
      </Pressable>
    </View>
  );
}

const styles = StyleSheet.create({
  bar: {
    flexDirection: "row",
    justifyContent: "space-around",
    alignItems: "center",
    paddingTop: 8,
    backgroundColor: color.bg,
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: color.line2,
  },
  tab: { alignItems: "center", gap: 2, minWidth: 64, minHeight: 44, justifyContent: "center" },
  label: { fontFamily: font.uiMedium, fontSize: 11 },
  add: { backgroundColor: color.accent, borderRadius: radius.sm, paddingHorizontal: 10, paddingVertical: 4 },
});
