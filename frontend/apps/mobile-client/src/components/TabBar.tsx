import { router, usePathname } from "expo-router";
import { Pressable, StyleSheet, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { type MessageKey, useLanguage } from "../lib/i18n";
import { color, font, radius } from "../lib/theme";
import { Icon, type IconName } from "./ui";

// Bottom bar from screens 04, 07, 13 and 16: Home, Discover, Create,
// Inbox and Me. Selected tabs use the filled icon and bold label.
const TABS: { path: string; label: MessageKey; icon: IconName; iconOn: IconName }[] = [
  { path: "/feed", label: "tab.home", icon: "home", iconOn: "home" },
  { path: "/discover", label: "tab.discover", icon: "explore", iconOn: "explore" },
  { path: "/inbox", label: "tab.inbox", icon: "chat-bubble-outline", iconOn: "chat-bubble" },
  { path: "/me", label: "tab.me", icon: "person-outline", iconOn: "person" },
];

export function TabBar() {
  const path = usePathname();
  const insets = useSafeAreaInsets();
  const { t: tr } = useLanguage();
  const tab = (t: (typeof TABS)[number]) => {
    const on = path === t.path;
    return (
      <Pressable
        key={t.path}
        accessibilityRole="button"
        accessibilityState={{ selected: on }}
        accessibilityLabel={tr(t.label)}
        style={styles.tab}
        onPress={() => !on && router.replace(t.path as never)}
      >
        <Icon name={on ? t.iconOn : t.icon} tint={on ? color.text : color.muted} />
        <Text style={[styles.label, { color: on ? color.text : color.muted, fontFamily: on ? font.uiBold : font.uiMedium }]}>{tr(t.label)}</Text>
      </Pressable>
    );
  };
  return (
    <View style={[styles.bar, { paddingBottom: Math.max(insets.bottom, 8) }]} role="navigation" accessibilityLabel="Main">
      {tab(TABS[0]!)}
      {tab(TABS[1]!)}
      <Pressable accessibilityRole="button" accessibilityLabel={tr("tab.post")} style={styles.tab} onPress={() => router.push("/camera")}>
        <View style={styles.add}>
          <Icon name="add" tint={color.onAccent} />
        </View>
      </Pressable>
      {tab(TABS[2]!)}
      {tab(TABS[3]!)}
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
  tab: { alignItems: "center", gap: 2, flex: 1, minHeight: 44, justifyContent: "center" },
  label: { fontSize: 11 },
  add: { backgroundColor: color.accent, borderRadius: radius.sm, paddingHorizontal: 12, paddingVertical: 4 },
});
