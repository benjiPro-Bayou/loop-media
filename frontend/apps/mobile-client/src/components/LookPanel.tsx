import { useState } from "react";
import { Pressable, ScrollView, StyleSheet, Text, View, type LayoutChangeEvent } from "react-native";
import { EFFECTS, FILTERS, MASKS, describeLook, isNeutral, type Look } from "../lib/look";
import { color, font, radius } from "../lib/theme";
import { IconButton } from "./kit";
import { Icon, type IconName } from "./ui";

// The Filters / Beauty / Effects / AR panel (ADR 0039, ADR 0050). It sits over the bottom
// of the camera or clip, not in a modal, so the live preview stays in view
// while the creator picks.
export type LookTab = "Filters" | "Beauty" | "Effects" | "AR";
const TABS: LookTab[] = ["Filters", "Beauty", "Effects", "AR"];
const EFFECT_ICONS: Record<string, IconName> = {
  vignette: "vignette",
  grain: "grain",
  chroma: "blur-linear",
  mirror: "flip",
  pixelate: "grid-on",
  glow: "flare",
  snow: "ac-unit",
  hearts: "favorite",
  sparkle: "auto-awesome",
};
const MASK_ICONS: Record<string, IconName> = {
  glasses: "visibility",
  crown: "emoji-events",
  cat: "pets",
  blush: "face",
};

export function LookPanel({ look, onChange, tab, onTab, onClose }: { look: Look; onChange: (l: Look) => void; tab: LookTab; onTab: (t: LookTab) => void; onClose: () => void }) {
  const summary = describeLook(look);
  return (
    <View style={styles.panel} accessibilityLabel="Look">
      <View style={styles.head}>
        <ScrollView horizontal showsHorizontalScrollIndicator={false} style={{ flex: 1 }} contentContainerStyle={styles.tabs} accessibilityRole="tablist">
          {TABS.map((t) => (
            <Pressable key={t} onPress={() => onTab(t)} accessibilityRole="tab" accessibilityState={{ selected: t === tab }} accessibilityLabel={t} style={[styles.tab, t === tab && styles.tabOn]}>
              <Text style={[styles.tabText, t === tab && { color: color.onAccent }]}>{t}</Text>
            </Pressable>
          ))}
        </ScrollView>
        {!isNeutral(look) ? (
          <Pressable onPress={() => onChange({})} accessibilityRole="button" accessibilityLabel="Reset look" hitSlop={8}>
            <Text style={styles.reset}>Reset</Text>
          </Pressable>
        ) : null}
        <IconButton icon="check" label="Done" onPress={onClose} />
      </View>
      {tab === "Filters" ? (
        <>
          <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.row}>
            <Swatch label="None" selected={!look.filter} onPress={() => onChange({ ...look, filter: undefined, strength: undefined })} icon="block" />
            {FILTERS.map((f) => (
              <Swatch key={f.id} label={f.name} tint={f.swatch} selected={look.filter === f.id} onPress={() => onChange({ ...look, filter: f.id, strength: look.strength ?? 1 })} />
            ))}
          </ScrollView>
          {look.filter ? <Slider label="Strength" value={look.strength ?? 1} onChange={(v) => onChange({ ...look, strength: v })} /> : null}
        </>
      ) : tab === "Beauty" ? (
        <View style={{ gap: 6, paddingVertical: 4 }}>
          <Slider label="Smooth" value={look.smooth ?? 0} onChange={(v) => onChange({ ...look, smooth: v })} />
          <Slider label="Brighten" value={look.brighten ?? 0} onChange={(v) => onChange({ ...look, brighten: v })} />
          <Slider label="Slim face" value={look.slim ?? 0} onChange={(v) => onChange({ ...look, slim: v })} />
          {look.slim ? <Text style={styles.summary}>Face slimming shows live on the camera and in your posted video.</Text> : null}
        </View>
      ) : tab === "AR" ? (
        <>
          <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.row}>
            <Swatch label="None" selected={!look.mask} onPress={() => onChange({ ...look, mask: undefined })} icon="block" />
            {MASKS.map((m) => (
              <Swatch key={m.id} label={m.name} icon={MASK_ICONS[m.id] ?? "face"} selected={look.mask === m.id} onPress={() => onChange({ ...look, mask: m.id })} />
            ))}
          </ScrollView>
          {look.mask ? <Text style={styles.summary}>Masks follow up to two faces, live and in your posted video.</Text> : null}
        </>
      ) : (
        <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.row}>
          <Swatch label="None" selected={!look.effect} onPress={() => onChange({ ...look, effect: undefined })} icon="block" />
          {EFFECTS.map((e) => (
            <Swatch key={e.id} label={e.name} icon={EFFECT_ICONS[e.id] ?? "auto-awesome"} moving={e.animated} selected={look.effect === e.id} onPress={() => onChange({ ...look, effect: e.id })} />
          ))}
        </ScrollView>
      )}
      <Text style={styles.summary} numberOfLines={1} accessibilityLiveRegion="polite">
        {summary || "No look"}
      </Text>
    </View>
  );
}

function Swatch({ label, tint, icon, moving, selected, onPress }: { label: string; tint?: string; icon?: IconName; moving?: boolean; selected: boolean; onPress: () => void }) {
  return (
    <Pressable onPress={onPress} accessibilityRole="button" accessibilityState={{ selected }} accessibilityLabel={moving ? `${label}, animated` : label} style={styles.swatch}>
      <View style={[styles.swatchBox, { backgroundColor: tint ?? color.surface3 }, selected && styles.swatchOn]}>
        {icon ? <Icon name={icon} size={22} /> : null}
        {moving ? <View style={styles.moving} /> : null}
      </View>
      <Text style={[styles.swatchText, selected && { color: color.accent }]} numberOfLines={1}>
        {label}
      </Text>
    </Pressable>
  );
}

/** 0..1 slider; tap or drag the track, or use the accessibility actions. */
export function Slider({ label, value, onChange }: { label: string; value: number; onChange: (v: number) => void }) {
  const [width, setWidth] = useState(1);
  const set = (x: number) => onChange(Math.round(Math.min(1, Math.max(0, x / width)) * 20) / 20);
  const pct = Math.round(value * 100);
  return (
    <View style={styles.slider}>
      <Text style={styles.sliderLabel}>{label}</Text>
      <View
        style={styles.track}
        onLayout={(e: LayoutChangeEvent) => setWidth(Math.max(1, e.nativeEvent.layout.width))}
        onStartShouldSetResponder={() => true}
        onMoveShouldSetResponder={() => true}
        onResponderGrant={(e) => set(e.nativeEvent.locationX)}
        onResponderMove={(e) => set(e.nativeEvent.locationX)}
        onResponderTerminationRequest={() => false}
        accessible
        accessibilityRole="adjustable"
        accessibilityLabel={label}
        accessibilityValue={{ min: 0, max: 100, now: pct, text: `${pct}%` }}
        accessibilityActions={[{ name: "increment" }, { name: "decrement" }]}
        onAccessibilityAction={(e) => onChange(Math.min(1, Math.max(0, value + (e.nativeEvent.actionName === "increment" ? 0.1 : -0.1))))}
      >
        <View style={styles.rail} pointerEvents="none">
          <View style={[styles.fill, { width: `${pct}%` }]} />
        </View>
        <View style={[styles.knob, { left: `${pct}%` }]} pointerEvents="none" />
      </View>
      <Text style={styles.sliderValue}>{pct}</Text>
    </View>
  );
}

const styles = StyleSheet.create({
  panel: { position: "absolute", left: 0, right: 0, bottom: 0, backgroundColor: "rgba(15,14,13,0.86)", borderTopLeftRadius: radius.lg, borderTopRightRadius: radius.lg, paddingHorizontal: 12, paddingTop: 8, paddingBottom: 10, gap: 8 },
  head: { flexDirection: "row", alignItems: "center", gap: 10 },
  tabs: { flexDirection: "row", gap: 6 },
  tab: { paddingHorizontal: 12, minHeight: 32, justifyContent: "center", borderRadius: radius.pill, backgroundColor: color.surface3 },
  tabOn: { backgroundColor: color.accent },
  tabText: { fontFamily: font.uiBold, fontSize: 13, color: color.text },
  reset: { fontFamily: font.uiBold, fontSize: 13, color: color.muted },
  row: { gap: 10, paddingVertical: 2 },
  swatch: { alignItems: "center", gap: 4, width: 62 },
  swatchBox: { width: 52, height: 52, borderRadius: radius.md, alignItems: "center", justifyContent: "center", borderWidth: 2, borderColor: "transparent" },
  swatchOn: { borderColor: color.accent },
  // A small dot marks animated effects.
  moving: { position: "absolute", top: 5, right: 5, width: 7, height: 7, borderRadius: 4, backgroundColor: color.accent },
  swatchText: { fontFamily: font.uiMedium, fontSize: 11, color: color.text },
  slider: { flexDirection: "row", alignItems: "center", gap: 10 },
  sliderLabel: { width: 70, fontFamily: font.uiMedium, fontSize: 12, color: color.text },
  track: { flex: 1, height: 36, justifyContent: "center" },
  rail: { height: 4, borderRadius: 2, backgroundColor: color.line2, overflow: "hidden" },
  fill: { height: 4, backgroundColor: color.accent },
  knob: { position: "absolute", width: 20, height: 20, marginLeft: -10, borderRadius: 10, backgroundColor: color.text },
  sliderValue: { width: 30, textAlign: "right", fontFamily: font.uiMedium, fontSize: 12, color: color.muted },
  summary: { fontFamily: font.uiMedium, fontSize: 11, color: color.muted, textAlign: "center" },
});
