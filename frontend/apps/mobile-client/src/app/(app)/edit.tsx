import { router, useLocalSearchParams } from "expo-router";
import { useEffect, useState } from "react";
import { Image, Pressable, StyleSheet, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { EditOverlay } from "../../components/EditOverlay";
import { EditToolSheet, type EditTool } from "../../components/EditTools";
import { IconButton, goBack, kit } from "../../components/kit";
import { LookPanel, type LookTab } from "../../components/LookPanel";
import { LookVideo } from "../../components/LookVideo";
import { SoundsSheet } from "../../components/SoundsSheet";
import { Button, Icon, Notice, Screen, type IconName } from "../../components/ui";
import { setCreation, useCreation } from "../../lib/creation";
import { BACKGROUNDS, describeEdit } from "../../lib/edit";
import { describeLook } from "../../lib/look";
import { color, font, radius } from "../../lib/theme";

// Screen 10 Edit: plays back the recorded clip (or shows the photo or text
// post) with the chosen sound and the editing tools. Filters, Beauty and
// Effects change the camera look, shown live on the clip and baked into
// the published video (ADR 0039). Text, Stickers, Voice, Captions and Trim
// change the edit (ADR 0046): text, stickers and captions show over the
// clip and can be dragged; the media worker bakes all of it in.
const LOOK_TOOLS: Record<string, LookTab> = { Effects: "Effects", Filters: "Filters", Beauty: "Beauty" };
const EDIT_TOOLS: Record<string, EditTool> = { Text: "Text", Stickers: "Stickers", Voice: "Voice", Captions: "Captions", Trim: "Trim" };
const TOOLS: { n: string; i: IconName }[] = [
  { n: "Filters", i: "filter-vintage" },
  { n: "Beauty", i: "face-retouching-natural" },
  { n: "Effects", i: "auto-awesome" },
  { n: "Text", i: "title" },
  { n: "Stickers", i: "sticky-note-2" },
  { n: "Voice", i: "graphic-eq" },
  { n: "Captions", i: "closed-caption" },
  { n: "Trim", i: "content-cut" },
];

export default function Edit() {
  const insets = useSafeAreaInsets();
  const { uri, sound, look, edit, kind, text } = useCreation();
  const [tool, setTool] = useState<EditTool | null>(null);
  const setEdit = (e: typeof edit) => setCreation({ edit: e });
  const editText = describeEdit(edit);
  const { from } = useLocalSearchParams<{ from?: string }>();
  const next = () => (from === "post" && router.canGoBack() ? router.back() : router.push("/post"));
  const [sounds, setSounds] = useState(false);
  const [note, setNote] = useState<string | null>(null);
  const [panel, setPanel] = useState<LookTab | null>(null);
  const lookText = describeLook(look);
  useEffect(() => {
    if (!note) return;
    const t = setTimeout(() => setNote(null), 2600);
    return () => clearTimeout(t);
  }, [note]);

  return (
    <Screen style={{ backgroundColor: "#000" }}>
      <View style={styles.stage}>
        {kind === "text" ? (
          <View style={[StyleSheet.absoluteFill, styles.textPost, { backgroundColor: BACKGROUNDS[edit.background ?? "night"].bg }]}>
            <Text style={[styles.textPostText, { color: BACKGROUNDS[edit.background ?? "night"].fg }]}>{text}</Text>
          </View>
        ) : kind === "photo" && uri ? (
          <Image source={{ uri }} style={StyleSheet.absoluteFill} resizeMode="contain" accessibilityLabel="Your photo" />
        ) : uri ? (
          <LookVideo uri={uri} look={look} />
        ) : (
          <Text style={[kit.overlayLabel, { alignSelf: "center" }]}>RECORDED CLIP PREVIEW</Text>
        )}
        <EditOverlay edit={edit} onChange={setEdit} />
        <View style={[styles.top, { paddingTop: insets.top + 6 }]}>
          <IconButton icon="arrow-back-ios-new" label="Back" size={22} onPress={() => goBack("/camera")} />
          <Pressable style={styles.soundPill} onPress={() => setSounds(true)} accessibilityRole="button" accessibilityLabel={sound ? `Sound: ${sound.t}` : "Add sound"}>
            <Icon name="music-note" size={16} />
            <Text style={styles.soundText} numberOfLines={1}>
              {sound ? `${sound.t} · ${sound.a}` : "Add sound"}
            </Text>
          </Pressable>
          <View style={{ width: 40 }} />
        </View>
        <View style={[styles.tools, { top: insets.top + 64 }]}>
          {TOOLS.map((t) => (
            <Pressable
              key={t.n}
              onPress={() => {
                const tab = LOOK_TOOLS[t.n];
                if (tab) setPanel((p) => (p === tab ? null : tab));
                else if (EDIT_TOOLS[t.n]) {
                  setPanel(null);
                  if (kind !== "video" && (t.n === "Voice" || t.n === "Trim")) setNote(`${t.n} works on videos.`);
                  else setTool(EDIT_TOOLS[t.n]!);
                }
              }}
              accessibilityRole="button"
              accessibilityLabel={t.n}
              style={styles.tool}
            >
              <Icon name={t.i} size={24} tint={LOOK_TOOLS[t.n] && LOOK_TOOLS[t.n] === panel ? color.accent : color.text} />
              <Text style={styles.toolText}>{t.n}</Text>
            </Pressable>
          ))}
        </View>
        {editText && !panel ? (
          <View style={[styles.lookTag, { bottom: lookText ? 46 : 12 }]} accessibilityLabel={`Edit: ${editText}`}>
            <Icon name="content-cut" size={14} tint={color.accent} />
            <Text style={styles.lookText} numberOfLines={1}>
              {editText}
            </Text>
          </View>
        ) : null}
        {lookText && !panel ? (
          <View style={styles.lookTag} accessibilityLabel={`Look: ${lookText}`}>
            <Icon name="auto-awesome" size={14} tint={color.accent} />
            <Text style={styles.lookText} numberOfLines={1}>
              {lookText}
            </Text>
          </View>
        ) : null}
        {note ? (
          <View style={styles.note}>
            <Notice tone="ok" title={note} />
          </View>
        ) : null}
        {panel ? <LookPanel look={look} onChange={(l) => setCreation({ look: l })} tab={panel} onTab={setPanel} onClose={() => setPanel(null)} /> : null}
      </View>
      <View style={[styles.bottom, { paddingBottom: Math.max(insets.bottom, 12) }]}>
        <View style={styles.timeline} accessibilityRole="image" accessibilityLabel="Timeline">
          {[0, 1, 2, 3, 4, 5].map((i) => (
            <View key={i} style={[styles.frame, i > 0 && { borderLeftWidth: 1, borderLeftColor: color.line2 }]} />
          ))}
          <View style={styles.playhead} />
        </View>
        <View style={styles.actions}>
          <Pressable style={styles.story} onPress={next} accessibilityRole="button" accessibilityLabel="Your story">
            <View style={styles.storyDot} />
            <Text style={styles.storyText}>Your story</Text>
          </Pressable>
          <Button label="Next" onPress={next} style={{ flex: 1 }} />
        </View>
      </View>
      <SoundsSheet visible={sounds} onClose={() => setSounds(false)} />
      <EditToolSheet tool={tool} edit={edit} onChange={setEdit} onClose={() => setTool(null)} />
    </Screen>
  );
}

const styles = StyleSheet.create({
  stage: { flex: 1, backgroundColor: color.surface, justifyContent: "center", borderBottomLeftRadius: 16, borderBottomRightRadius: 16, overflow: "hidden" },
  top: { position: "absolute", left: 0, right: 0, top: 0, flexDirection: "row", alignItems: "center", justifyContent: "space-between", paddingHorizontal: 10 },
  soundPill: { flexDirection: "row", alignItems: "center", gap: 6, backgroundColor: "rgba(15,14,13,0.7)", borderRadius: radius.pill, paddingHorizontal: 14, minHeight: 34, maxWidth: 240 },
  soundText: { fontFamily: font.uiBold, fontSize: 13, color: color.text },
  tools: { position: "absolute", right: 10, gap: 12, alignItems: "center" },
  tool: { alignItems: "center", gap: 2, minWidth: 48, minHeight: 44 },
  toolText: { fontFamily: font.uiMedium, fontSize: 10, color: color.text },
  note: { position: "absolute", left: 16, right: 16, bottom: 16 },
  lookTag: { position: "absolute", left: 12, bottom: 12, flexDirection: "row", alignItems: "center", gap: 6, backgroundColor: "rgba(15,14,13,0.7)", borderRadius: radius.pill, paddingHorizontal: 10, minHeight: 28, maxWidth: "70%" },
  lookText: { fontFamily: font.uiBold, fontSize: 12, color: color.text },
  bottom: { padding: 14, gap: 12, backgroundColor: "#000" },
  timeline: { flexDirection: "row", height: 44, borderRadius: radius.sm, borderWidth: 2, borderColor: color.accent, overflow: "hidden" },
  frame: { flex: 1, backgroundColor: color.surface2 },
  playhead: { position: "absolute", left: "34%", top: -4, bottom: -4, width: 2, backgroundColor: color.text },
  actions: { flexDirection: "row", gap: 10 },
  story: { flex: 1, flexDirection: "row", alignItems: "center", justifyContent: "center", gap: 8, backgroundColor: color.surface3, borderRadius: radius.lg, minHeight: 52 },
  storyDot: { width: 20, height: 20, borderRadius: 10, backgroundColor: "#6fd0c9" },
  textPost: { alignItems: "center", justifyContent: "center", padding: 32 },
  textPostText: { fontFamily: font.uiBold, fontSize: 30, lineHeight: 38, textAlign: "center" },
  storyText: { fontFamily: font.uiBold, fontSize: 15, color: color.text },
});
