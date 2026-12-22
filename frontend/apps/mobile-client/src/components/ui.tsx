import MaterialIcons from "@expo/vector-icons/MaterialIcons";
import type { ComponentProps, ReactNode } from "react";
import { ActivityIndicator, Image, Pressable, StyleSheet, Text, View, type StyleProp, type ViewStyle } from "react-native";
import { initials } from "../lib/format";
import { color, font, radius } from "../lib/theme";

export type IconName = ComponentProps<typeof MaterialIcons>["name"];

/** Material icons; the design uses Material Symbols Rounded, which has the same names. */
export function Icon({ name, size = 24, tint = color.text }: { name: IconName; size?: number; tint?: string }) {
  return <MaterialIcons name={name} size={size} color={tint} aria-hidden accessibilityElementsHidden importantForAccessibility="no" />;
}

const AVATAR_TINTS = ["#e8a87c", "#6fd0c9", "#c4f252", "#b5a3f5", "#f2c14e"];

/** The profile photo (src), or initials on a colour chosen from the name. */
export function Avatar({ name, size = 40, src }: { name: string; size?: number; src?: string | undefined }) {
  const tint = AVATAR_TINTS[[...name].reduce((a, c) => a + c.charCodeAt(0), 0) % AVATAR_TINTS.length];
  return (
    <View style={[styles.avatar, { width: size, height: size, borderRadius: size / 2, backgroundColor: tint }]} aria-hidden accessibilityElementsHidden importantForAccessibility="no-hide-descendants">
      <Text style={[styles.avatarText, { fontSize: size * 0.34 }]} aria-hidden>
        {initials(name)}
      </Text>
      {/* Over the initials, which show until it has loaded. */}
      {src ? <Image source={{ uri: src }} style={{ position: "absolute", width: size, height: size, borderRadius: size / 2 }} /> : null}
    </View>
  );
}

export function Button({
  label,
  onPress,
  variant = "primary",
  icon,
  disabled,
  busy,
  style,
}: {
  label: string;
  onPress: () => void;
  variant?: "primary" | "secondary";
  icon?: IconName;
  disabled?: boolean;
  busy?: boolean;
  style?: StyleProp<ViewStyle>;
}) {
  const primary = variant === "primary";
  const fg = primary ? color.onAccent : color.text;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      accessibilityState={{ disabled: !!disabled, busy: !!busy }}
      onPress={onPress}
      disabled={disabled || busy}
      style={({ pressed }) => [
        styles.btn,
        { backgroundColor: primary ? color.accent : color.surface3, opacity: disabled ? 0.45 : pressed ? 0.85 : 1 },
        style,
      ]}
    >
      {busy ? <ActivityIndicator accessibilityLabel="Loading" color={fg} /> : icon ? <Icon name={icon} size={20} tint={fg} /> : null}
      <Text style={[styles.btnText, { color: fg }]}>{label}</Text>
    </Pressable>
  );
}

export function Notice({ title, detail, tone = "error" }: { title: string; detail?: string; tone?: "error" | "ok" }) {
  return (
    <View style={[styles.notice, { borderColor: tone === "error" ? color.live : color.accent }]} accessibilityRole="alert">
      <Text style={styles.noticeTitle}>{title}</Text>
      {detail ? <Text style={styles.noticeDetail}>{detail}</Text> : null}
    </View>
  );
}

export function Screen({ children, style }: { children: ReactNode; style?: StyleProp<ViewStyle> }) {
  return <View style={[{ flex: 1, backgroundColor: color.bg }, style]}>{children}</View>;
}

const styles = StyleSheet.create({
  avatar: { alignItems: "center", justifyContent: "center" },
  avatarText: { fontFamily: font.uiBold, color: color.onAccent },
  btn: {
    minHeight: 52,
    borderRadius: radius.lg,
    paddingHorizontal: 20,
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "center",
    gap: 8,
  },
  btnText: { fontFamily: font.uiBold, fontSize: 15 },
  notice: { borderWidth: 1, borderRadius: radius.md, padding: 12, backgroundColor: color.surface, gap: 4 },
  noticeTitle: { fontFamily: font.uiBold, color: color.text, fontSize: 14 },
  noticeDetail: { fontFamily: font.ui, color: color.text2, fontSize: 13 },
});
