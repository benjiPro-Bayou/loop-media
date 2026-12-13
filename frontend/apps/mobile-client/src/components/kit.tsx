import { router } from "expo-router";
import type { ReactNode } from "react";
import {
  Image,
  KeyboardAvoidingView,
  Modal,
  Platform,
  Pressable,
  ScrollView,
  StyleSheet,
  Switch,
  Text,
  TextInput,
  View,
  type StyleProp,
  type ViewStyle,
} from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { preview } from "../lib/preview";
import { color, font, radius } from "../lib/theme";
import { Icon, type IconName } from "./ui";

// Shared building blocks for the Loop mobile screens, taken from the
// design's recurring patterns: header bar, grouped list rows, chips,
// underline tabs, bottom sheets, grid tiles and empty states.

export function goBack(fallback = "/feed") {
  if (router.canGoBack()) router.back();
  else router.replace(fallback as never);
}

export function IconButton({
  icon,
  label,
  onPress,
  size = 24,
  tint = color.text,
  style,
}: {
  icon: IconName;
  label: string;
  onPress?: () => void;
  size?: number;
  tint?: string;
  style?: StyleProp<ViewStyle>;
}) {
  return (
    <Pressable onPress={onPress} accessibilityRole="button" accessibilityLabel={label} hitSlop={8} style={({ pressed }) => [styles.iconBtn, { opacity: pressed ? 0.6 : 1 }, style]}>
      <Icon name={icon} size={size} tint={tint} />
    </Pressable>
  );
}

/** Top bar: back chevron, centred title, optional actions. */
export function Header({
  title,
  back = true,
  onBack,
  left,
  right,
  center,
  backIcon = "arrow-back-ios-new",
}: {
  title?: string;
  back?: boolean;
  onBack?: () => void;
  left?: ReactNode;
  right?: ReactNode;
  center?: ReactNode;
  backIcon?: IconName;
}) {
  const insets = useSafeAreaInsets();
  return (
    <View style={[styles.header, { paddingTop: insets.top }]}>
      <View style={styles.headerSide}>{left ?? (back ? <IconButton icon={backIcon} label={backIcon === "close" ? "Close" : "Back"} size={22} onPress={onBack ?? (() => goBack())} /> : null)}</View>
      <View style={styles.headerCenter}>
        {center ?? (
          <Text style={styles.headerTitle} accessibilityRole="header" numberOfLines={1}>
            {title}
          </Text>
        )}
      </View>
      <View style={[styles.headerSide, { justifyContent: "flex-end" }]}>{right}</View>
    </View>
  );
}

/** Marks screens that show sample content (test builds only). */
export function PreviewTag() {
  if (!preview) return null;
  return (
    <View style={styles.previewTag}>
      <Text style={styles.previewText}>PREVIEW</Text>
    </View>
  );
}

export function SectionLabel({ children }: { children: string }) {
  return (
    <Text style={styles.section} accessibilityRole="header">
      {children.toUpperCase()}
    </Text>
  );
}

export function Group({ children, style }: { children: ReactNode; style?: StyleProp<ViewStyle> }) {
  return <View style={[styles.group, style]}>{children}</View>;
}

export function Toggle({ value, onChange, label }: { value: boolean; onChange: (v: boolean) => void; label: string }) {
  return (
    <Switch
      value={value}
      onValueChange={onChange}
      accessibilityLabel={label}
      trackColor={{ false: color.line2, true: color.accent }}
      thumbColor={value ? color.onAccent : color.muted}
      {...(Platform.OS === "web" ? ({ activeThumbColor: color.onAccent } as object) : {})}
    />
  );
}

export function Row({
  icon,
  label,
  sub,
  value,
  onPress,
  toggle,
  chevron,
  tint = color.text,
  last,
}: {
  icon?: IconName;
  label: string;
  sub?: string;
  value?: string;
  onPress?: () => void;
  toggle?: { value: boolean; onChange: (v: boolean) => void };
  chevron?: boolean;
  tint?: string;
  last?: boolean;
}) {
  const body = (
    <>
      {icon ? <Icon name={icon} size={20} tint={tint === color.text ? color.text2 : tint} /> : null}
      <View style={{ flex: 1, gap: 2 }}>
        <Text style={[styles.rowLabel, { color: tint }]}>{label}</Text>
        {sub ? <Text style={styles.rowSub}>{sub}</Text> : null}
      </View>
      {value ? <Text style={styles.rowValue}>{value}</Text> : null}
      {toggle ? <Toggle value={toggle.value} onChange={toggle.onChange} label={label} /> : null}
      {(chevron ?? !!onPress) && !toggle ? <Icon name="chevron-right" size={20} tint={color.muted2} /> : null}
    </>
  );
  const style = [styles.row, !last && styles.rowLine];
  if (!onPress) return <View style={style}>{body}</View>;
  return (
    <Pressable onPress={onPress} accessibilityRole="button" style={({ pressed }) => [style, pressed && { backgroundColor: color.surface3 }]}>
      {body}
    </Pressable>
  );
}

export function Chip({
  label,
  selected,
  onPress,
  icon,
  style,
}: {
  label: string;
  selected?: boolean;
  onPress?: () => void;
  icon?: IconName;
  style?: StyleProp<ViewStyle>;
}) {
  const fg = selected ? color.onAccent : color.text;
  return (
    <Pressable
      onPress={onPress}
      disabled={!onPress}
      accessibilityRole={onPress ? "button" : undefined}
      accessibilityState={onPress ? { selected: !!selected } : undefined}
      accessibilityLabel={label}
      style={[styles.chip, { backgroundColor: selected ? color.text : color.surface3 }, style]}
    >
      {icon ? <Icon name={icon} size={16} tint={fg} /> : null}
      <Text style={[styles.chipText, { color: fg }]}>{label}</Text>
    </Pressable>
  );
}

export function SmallButton({
  label,
  onPress,
  tone = "surface",
  icon,
  style,
  a11yLabel,
}: {
  label: string;
  onPress?: () => void;
  tone?: "accent" | "surface" | "coral" | "light";
  icon?: IconName;
  style?: StyleProp<ViewStyle>;
  /** Needed when the button shows only an icon. */
  a11yLabel?: string;
}) {
  const bg = { accent: color.accent, surface: color.surface3, coral: color.live, light: color.text }[tone];
  const fg = tone === "surface" ? color.text : color.onAccent;
  return (
    <Pressable onPress={onPress} accessibilityRole="button" accessibilityLabel={a11yLabel ?? label} style={({ pressed }) => [styles.small, { backgroundColor: bg, opacity: pressed ? 0.8 : 1 }, style]}>
      {icon ? <Icon name={icon} size={18} tint={fg} /> : null}
      {label ? <Text style={[styles.smallText, { color: fg }]}>{label}</Text> : null}
    </Pressable>
  );
}

/** Underline tabs (Phone/Email, Top/Videos/Users, Overview/Content…). */
export function Tabs<T extends string>({
  tabs,
  value,
  onChange,
  scroll,
  icons,
  stretch,
}: {
  tabs: readonly T[];
  value: T;
  onChange: (t: T) => void;
  scroll?: boolean;
  icons?: Partial<Record<T, IconName>>;
  stretch?: boolean;
}) {
  const items = tabs.map((t) => {
    const on = t === value;
    const icon = icons?.[t];
    return (
      <Pressable
        key={t}
        onPress={() => onChange(t)}
        accessibilityRole="tab"
        accessibilityState={{ selected: on }}
        accessibilityLabel={t}
        style={[styles.tab, stretch && { flex: 1 }, on && styles.tabOn]}
      >
        {icon ? <Icon name={icon} size={22} tint={on ? color.text : color.muted} /> : <Text style={[styles.tabText, { color: on ? color.text : color.muted }]}>{t}</Text>}
      </Pressable>
    );
  });
  return (
    <View accessibilityRole="tablist" style={styles.tabs}>
      {scroll ? (
        <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={{ paddingHorizontal: 12 }}>
          {items}
        </ScrollView>
      ) : (
        <View style={{ flexDirection: "row", paddingHorizontal: stretch ? 0 : 12 }}>{items}</View>
      )}
    </View>
  );
}

/** Rounded bottom sheet over the current screen. */
export function Sheet({
  visible,
  onClose,
  title,
  children,
  height = "70%",
  left,
}: {
  visible: boolean;
  onClose: () => void;
  title?: string;
  children: ReactNode;
  height?: `${number}%` | "auto";
  left?: ReactNode;
}) {
  const insets = useSafeAreaInsets();
  return (
    <Modal visible={visible} transparent animationType="slide" onRequestClose={onClose}>
      <View style={styles.sheetRoot}>
        <Pressable style={StyleSheet.absoluteFill} onPress={onClose} accessibilityRole="button" accessibilityLabel="Close" />
        <KeyboardAvoidingView
          behavior={Platform.OS === "ios" ? "padding" : undefined}
          style={[styles.sheet, height === "auto" ? null : { height }, { paddingBottom: Math.max(insets.bottom, 12) }]}
          accessibilityViewIsModal
        >
          <View style={styles.grabber} />
          {title !== undefined ? (
            <View style={styles.sheetHeader}>
              <View style={styles.sheetSide}>{left}</View>
              <Text style={styles.sheetTitle} accessibilityRole="header">
                {title}
              </Text>
              <View style={[styles.sheetSide, { alignItems: "flex-end" }]}>
                <IconButton icon="close" label="Close" onPress={onClose} />
              </View>
            </View>
          ) : null}
          {children}
        </KeyboardAvoidingView>
      </View>
    </Modal>
  );
}

/** Video tile: the published thumbnail when there is one, else the striped placeholder. */
export function Tile({
  label,
  pinned,
  onPress,
  style,
  children,
  a11y,
  cover,
}: {
  cover?: string;
  label?: string;
  pinned?: boolean;
  onPress?: () => void;
  style?: StyleProp<ViewStyle>;
  children?: ReactNode;
  a11y?: string;
}) {
  return (
    <Pressable onPress={onPress} disabled={!onPress} accessibilityRole={onPress ? "button" : label ? undefined : "image"} accessibilityLabel={label ? undefined : (a11y ?? "Video")} style={[styles.tile, style]}>
      {cover ? <Image source={{ uri: cover }} style={StyleSheet.absoluteFill} resizeMode="cover" accessibilityIgnoresInvertColors /> : <View style={styles.stripe} />}
      {pinned ? (
        <View style={styles.pinned}>
          <Text style={styles.pinnedText}>Pinned</Text>
        </View>
      ) : null}
      {label ? (
        <View style={styles.tileLabel}>
          <Icon name="play-arrow" size={14} />
          <Text style={styles.tileText}>{label}</Text>
        </View>
      ) : null}
      {children}
    </Pressable>
  );
}

export function Empty({ icon, title, detail, children }: { icon: IconName; title: string; detail?: string; children?: ReactNode }) {
  return (
    <View style={styles.empty}>
      <View style={styles.emptyIcon}>
        <Icon name={icon} size={28} tint={color.muted} />
      </View>
      <Text style={styles.emptyTitle}>{title}</Text>
      {detail ? <Text style={styles.emptyDetail}>{detail}</Text> : null}
      {children}
    </View>
  );
}

export function SearchField({
  value,
  onChange,
  placeholder = "Search",
  onSubmit,
  autoFocus,
  onFocus,
  style,
}: {
  value: string;
  onChange: (v: string) => void;
  placeholder?: string;
  onSubmit?: () => void;
  autoFocus?: boolean;
  onFocus?: () => void;
  style?: StyleProp<ViewStyle>;
}) {
  return (
    <View style={[styles.search, style]}>
      <Icon name="search" size={20} tint={color.muted} />
      <TextInput
        style={styles.searchInput}
        value={value}
        onChangeText={onChange}
        placeholder={placeholder}
        placeholderTextColor={color.muted}
        accessibilityLabel={placeholder}
        returnKeyType="search"
        onSubmitEditing={onSubmit}
        autoFocus={autoFocus}
        onFocus={onFocus}
        maxLength={100}
      />
      {value ? <IconButton icon="cancel" label="Clear search" size={18} tint={color.muted} onPress={() => onChange("")} /> : null}
    </View>
  );
}

/** Scrollable page body with standard padding. */
export function Page({ children, style }: { children: ReactNode; style?: StyleProp<ViewStyle> }) {
  const insets = useSafeAreaInsets();
  return (
    <ScrollView contentContainerStyle={[{ padding: 16, gap: 12, paddingBottom: insets.bottom + 24 }, style]} keyboardShouldPersistTaps="handled">
      {children}
    </ScrollView>
  );
}

export const kit = StyleSheet.create({
  h1: { fontFamily: font.display, fontSize: 28, color: color.text, letterSpacing: -0.5 },
  body: { fontFamily: font.ui, fontSize: 14, color: color.text2, lineHeight: 20 },
  muted: { fontFamily: font.ui, fontSize: 12, color: color.muted },
  bold: { fontFamily: font.uiBold, fontSize: 15, color: color.text },
  overlayLabel: { fontFamily: "monospace", fontSize: 10, letterSpacing: 2, color: color.muted },
});

const styles = StyleSheet.create({
  iconBtn: { minWidth: 40, minHeight: 40, flexShrink: 0, alignItems: "center", justifyContent: "center" },
  header: { flexDirection: "row", alignItems: "center", paddingHorizontal: 8, minHeight: 52 },
  headerSide: { width: 96, flexDirection: "row", alignItems: "center" },
  headerCenter: { flex: 1, alignItems: "center" },
  headerTitle: { fontFamily: font.uiBold, fontSize: 15, color: color.text },
  previewTag: { alignSelf: "center", backgroundColor: color.surface3, borderRadius: radius.sm, paddingHorizontal: 6, paddingVertical: 2, borderWidth: 1, borderColor: color.line2 },
  previewText: { fontFamily: font.uiBold, fontSize: 9, letterSpacing: 1, color: color.muted },
  section: { fontFamily: font.uiBold, fontSize: 11, letterSpacing: 0.6, color: color.muted, marginTop: 8, marginBottom: 2, paddingHorizontal: 4 },
  group: { backgroundColor: color.surface, borderRadius: radius.md, overflow: "hidden" },
  row: { flexDirection: "row", alignItems: "center", gap: 14, paddingHorizontal: 14, minHeight: 50, paddingVertical: 10 },
  rowLine: { borderBottomWidth: StyleSheet.hairlineWidth, borderBottomColor: color.line2 },
  rowLabel: { fontFamily: font.uiMedium, fontSize: 14 },
  rowSub: { fontFamily: font.ui, fontSize: 11, color: color.muted },
  rowValue: { fontFamily: font.ui, fontSize: 12, color: color.muted },
  chip: { flexDirection: "row", alignItems: "center", gap: 6, borderRadius: radius.pill, paddingHorizontal: 14, minHeight: 36, justifyContent: "center" },
  chipText: { fontFamily: font.uiBold, fontSize: 13 },
  small: { flexDirection: "row", alignItems: "center", justifyContent: "center", gap: 6, borderRadius: radius.sm, paddingHorizontal: 14, minHeight: 40 },
  smallText: { fontFamily: font.uiBold, fontSize: 13 },
  tabs: { borderBottomWidth: StyleSheet.hairlineWidth, borderBottomColor: color.line2 },
  tab: { paddingHorizontal: 10, paddingVertical: 12, alignItems: "center", borderBottomWidth: 2, borderBottomColor: "transparent", minHeight: 44 },
  tabOn: { borderBottomColor: color.text },
  tabText: { fontFamily: font.uiBold, fontSize: 13 },
  sheetRoot: { flex: 1, justifyContent: "flex-end", backgroundColor: "rgba(0,0,0,0.4)" },
  sheet: { backgroundColor: color.surface, borderTopLeftRadius: 20, borderTopRightRadius: 20, maxHeight: "92%", width: "100%", maxWidth: 520, alignSelf: "center" },
  grabber: { alignSelf: "center", width: 36, height: 4, borderRadius: 2, backgroundColor: color.line2, marginTop: 8 },
  sheetHeader: { flexDirection: "row", alignItems: "center", paddingHorizontal: 8, minHeight: 48 },
  sheetSide: { width: 56 },
  sheetTitle: { flex: 1, textAlign: "center", fontFamily: font.uiBold, fontSize: 14, color: color.text },
  tile: { backgroundColor: "#1d1c1a", overflow: "hidden", justifyContent: "flex-end" },
  stripe: { position: "absolute", top: 0, left: 0, right: 0, bottom: 0, backgroundColor: color.surface2, opacity: 0.6 },
  pinned: { position: "absolute", top: 6, left: 6, backgroundColor: color.live, borderRadius: 4, paddingHorizontal: 5, paddingVertical: 2 },
  pinnedText: { fontFamily: font.uiBold, fontSize: 10, color: color.onAccent },
  tileLabel: { flexDirection: "row", alignItems: "center", gap: 2, padding: 6 },
  tileText: { fontFamily: font.uiBold, fontSize: 11, color: color.text },
  empty: { alignItems: "center", justifyContent: "center", padding: 32, gap: 8 },
  emptyIcon: { width: 56, height: 56, borderRadius: 28, backgroundColor: color.surface3, alignItems: "center", justifyContent: "center", marginBottom: 4 },
  emptyTitle: { fontFamily: font.uiBold, fontSize: 15, color: color.text, textAlign: "center" },
  emptyDetail: { fontFamily: font.ui, fontSize: 13, color: color.muted, textAlign: "center", lineHeight: 18, maxWidth: 300 },
  search: { flexDirection: "row", alignItems: "center", gap: 8, backgroundColor: color.surface3, borderRadius: radius.sm, paddingLeft: 12, paddingRight: 2, minHeight: 44, flex: 1 },
  searchInput: { flex: 1, minWidth: 0, fontFamily: font.ui, fontSize: 14, color: color.text, paddingVertical: 8 },
});
