import { useState } from "react";
import { Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { setCreation } from "../lib/creation";
import { usePref } from "../lib/prefs";
import { preview, sounds } from "../lib/preview";
import { color, font, radius } from "../lib/theme";
import { Empty, IconButton, PreviewTag, SearchField, Sheet, Tabs } from "./kit";
import { Button, Icon } from "./ui";

// Screen 11 Sounds. The catalogue comes from the sounds service (licensed
// music is an open question); test builds show sample sounds. "Original"
// keeps the clip's own audio.
const TABS = ["For you", "Trending", "Saved", "Original"] as const;

export function SoundsSheet({ visible, onClose }: { visible: boolean; onClose: () => void }) {
  const [tab, setTab] = useState<(typeof TABS)[number]>("For you");
  const [q, setQ] = useState("");
  const [picked, setPicked] = useState<string | null>(null);
  const [saved, setSaved] = usePref<string[]>("sounds.saved", []);
  const list = (preview ? sounds : [])
    .filter((s) => (tab === "Saved" ? saved.includes(s.t) : tab === "Original" ? false : true))
    .filter((s) => !q || `${s.t} ${s.a}`.toLowerCase().includes(q.toLowerCase()));
  const chosen = sounds.find((s) => s.t === picked);
  return (
    <Sheet visible={visible} onClose={onClose} title="Sounds" height="80%" left={<IconButton icon="tune" label="Sound settings" />}>
      <View style={{ paddingHorizontal: 14, gap: 4 }}>
        <SearchField value={q} onChange={setQ} placeholder="Search sounds" style={{ flex: 0 }} />
      </View>
      <Tabs tabs={TABS} value={tab} onChange={setTab} />
      <ScrollView contentContainerStyle={{ padding: 14, gap: 4 }}>
        <PreviewTag />
        {tab === "Original" ? (
          <Empty icon="mic" title="Use your clip’s own sound" detail="Your video keeps the sound you recorded.">
            <Button label="Use original sound" variant="secondary" onPress={() => { setCreation({ sound: null }); onClose(); }} />
          </Empty>
        ) : list.length === 0 ? (
          <Empty icon="library-music" title={tab === "Saved" ? "No saved sounds" : "No sounds yet"} detail={preview ? undefined : "The sound library isn’t available on this server yet."} />
        ) : (
          list.map((s) => {
            const on = s.t === picked;
            const isSaved = saved.includes(s.t);
            return (
              <Pressable key={s.t} onPress={() => setPicked(on ? null : s.t)} accessibilityRole="button" accessibilityState={{ selected: on }} accessibilityLabel={`${s.t} by ${s.a}`} style={[styles.row, on && { backgroundColor: "#252321" }]}>
                <View style={styles.cover}>
                  <Icon name={on ? "pause" : "play-arrow"} />
                </View>
                <View style={{ flex: 1 }}>
                  <Text style={styles.t}>{s.t}</Text>
                  <Text style={styles.a}>
                    {s.a} · {s.d}
                  </Text>
                  <Text style={styles.a}>{s.uses}</Text>
                </View>
                <IconButton icon={isSaved ? "bookmark" : "bookmark-border"} label={isSaved ? "Remove from saved" : "Save sound"} size={20} tint={isSaved ? color.accent : color.muted} onPress={() => setSaved(isSaved ? saved.filter((x) => x !== s.t) : [...saved, s.t])} />
              </Pressable>
            );
          })
        )}
      </ScrollView>
      {chosen ? (
        <View style={{ paddingHorizontal: 14, paddingTop: 8 }}>
          <Button label="Use this sound" onPress={() => { setCreation({ sound: { t: chosen.t, a: chosen.a } }); onClose(); }} />
        </View>
      ) : null}
    </Sheet>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: "row", alignItems: "center", gap: 12, padding: 8, borderRadius: radius.md },
  cover: { width: 52, height: 52, borderRadius: radius.sm, backgroundColor: color.surface3, alignItems: "center", justifyContent: "center" },
  t: { fontFamily: font.uiBold, fontSize: 14, color: color.text },
  a: { fontFamily: font.ui, fontSize: 11, color: color.muted },
});
