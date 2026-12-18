import { useState } from "react";
import { Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import { Group, Header, Page, Row, SectionLabel } from "../../../components/kit";
import { Icon, Notice, Screen } from "../../../components/ui";
import { topics } from "../../../lib/preview";
import { useSettings } from "../../../lib/settings";
import { color, font, radius } from "../../../lib/theme";

// Screen G8 Content preferences, stored on the server (ADR 0042). Muted
// keywords leave matching videos out of the For You feed; topic levels and
// restricted mode are kept for ranking and the apps.
const LEVELS = ["Less", "Default", "More"] as const;

export default function ContentPrefs() {
  const { settings, controls, update } = useSettings();
  const restricted = settings.content.restricted_mode || !!controls?.restricted_mode;
  const words = settings.content.keywords;
  const levels: Record<string, number> = { ...Object.fromEntries(topics.map(([n]) => [n, 2])), ...settings.content.topics };
  const setWords = (w: string[]) => update((s) => void (s.content.keywords = w));
  const setLevel = (n: string, v: number) => update((s) => void (s.content.topics = { ...s.content.topics, [n]: v }));
  const [draft, setDraft] = useState("");
  const [reset, setReset] = useState(false);
  const add = () => {
    const w = draft.trim().toLowerCase().slice(0, 40);
    if (w && !words.includes(w) && words.length < 200) setWords([...words, w]);
    setDraft("");
  };
  return (
    <Screen>
      <Header title="Content preferences" />
      <Page>
        <SectionLabel>Filters</SectionLabel>
        <Group>
          {controls?.restricted_mode ? (
            <Row icon="shield" label="Restricted mode" sub="Turned on by your parent" value="On" />
          ) : (
            <Row icon="shield" label="Restricted mode" sub="Limits content that may not suit everyone" toggle={{ value: restricted, onChange: (v) => update((s) => void (s.content.restricted_mode = v)) }} />
          )}
          <Row icon="filter-alt" label="Filter keywords" value={`${words.length} word${words.length === 1 ? "" : "s"}`} />
          <Row icon="refresh" label="Refresh your For You feed" sub="Start over as if you just joined" onPress={() => { update((s) => { s.interests = []; s.content.topics = {}; }); setReset(true); }} last />
        </Group>
        {reset ? <Notice tone="ok" title="Your For You feed will start fresh." /> : null}
        <SectionLabel>Your filtered keywords</SectionLabel>
        <View style={styles.words}>
          {words.map((w) => (
            <Pressable key={w} style={styles.word} onPress={() => setWords(words.filter((x) => x !== w))} accessibilityRole="button" accessibilityLabel={`Remove ${w}`}>
              <Text style={styles.wordText}>{w}</Text>
              <Icon name="close" size={14} />
            </Pressable>
          ))}
        </View>
        <View style={styles.addRow}>
          <TextInput style={styles.input} value={draft} onChangeText={setDraft} onSubmitEditing={add} placeholder="Add a keyword or #hashtag" placeholderTextColor={color.muted} accessibilityLabel="Add a keyword" maxLength={40} returnKeyType="done" />
          <Pressable onPress={add} accessibilityRole="button" accessibilityLabel="Add keyword" style={styles.addBtn}>
            <Icon name="add" tint={color.onAccent} />
          </Pressable>
        </View>
        <SectionLabel>Topics in your feed</SectionLabel>
        <Group>
          {Object.entries(levels).map(([n, v], i, all) => (
            <View key={n} style={[styles.topic, i < all.length - 1 && styles.line]}>
              <Text style={styles.topicName}>{n}</Text>
              <View style={styles.seg} accessibilityRole="radiogroup" accessibilityLabel={n}>
                {LEVELS.map((l, k) => {
                  const on = v === k + 1;
                  return (
                    <Pressable key={l} onPress={() => setLevel(n, k + 1)} accessibilityRole="radio" aria-checked={on} style={[styles.segBtn, on && { backgroundColor: color.text }]}>
                      <Text style={[styles.segText, { color: on ? color.onAccent : color.muted }]}>{l}</Text>
                    </Pressable>
                  );
                })}
              </View>
            </View>
          ))}
        </Group>
      </Page>
    </Screen>
  );
}

const styles = StyleSheet.create({
  words: { flexDirection: "row", flexWrap: "wrap", gap: 8 },
  word: { flexDirection: "row", alignItems: "center", gap: 6, backgroundColor: color.surface3, borderRadius: radius.pill, paddingHorizontal: 12, minHeight: 34 },
  wordText: { fontFamily: font.uiBold, fontSize: 12, color: color.text },
  addRow: { flexDirection: "row", gap: 8 },
  input: { flex: 1, minHeight: 44, backgroundColor: color.surface, borderRadius: radius.md, paddingHorizontal: 12, color: color.text, fontFamily: font.ui, fontSize: 14 },
  addBtn: { width: 44, height: 44, borderRadius: radius.md, backgroundColor: color.accent, alignItems: "center", justifyContent: "center" },
  topic: { flexDirection: "row", alignItems: "center", paddingHorizontal: 14, minHeight: 52, gap: 8 },
  line: { borderBottomWidth: StyleSheet.hairlineWidth, borderBottomColor: color.line2 },
  topicName: { flex: 1, fontFamily: font.uiMedium, fontSize: 13, color: color.text },
  seg: { flexDirection: "row", backgroundColor: color.surface3, borderRadius: radius.sm, padding: 2 },
  segBtn: { paddingHorizontal: 10, minHeight: 30, justifyContent: "center", borderRadius: 6 },
  segText: { fontFamily: font.uiBold, fontSize: 11 },
});
