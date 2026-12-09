import { router, useLocalSearchParams } from "expo-router";
import { useState } from "react";
import { Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Empty, IconButton, PreviewTag, SearchField, SmallButton, Tabs, Tile, goBack } from "../../components/kit";
import { Avatar, Icon, Screen } from "../../components/ui";
import { useEngagement } from "../../lib/engagement";
import { creator, preview, results, sounds } from "../../lib/preview";
import { color, font } from "../../lib/theme";

// Screen 08 Search results: Top, Videos, Users, Sounds and LIVE (Shop is
// out of the first release). Results come from the search service
// (OpenSearch); test builds show sample results until it is wired.
const TABS = ["Top", "Videos", "Users", "Sounds", "LIVE"] as const;

export default function Search() {
  const insets = useSafeAreaInsets();
  const params = useLocalSearchParams<{ q?: string }>();
  const [q, setQ] = useState(params.q ?? "");
  const [submitted, setSubmitted] = useState(params.q ?? "");
  const [tab, setTab] = useState<(typeof TABS)[number]>("Top");
  const eng = useEngagement();
  const following = eng.has("follow", creator.handle);
  const showUsers = tab === "Top" || tab === "Users";
  const showVideos = tab === "Top" || tab === "Videos";
  return (
    <Screen style={{ paddingTop: insets.top }}>
      <View style={styles.top}>
        <IconButton icon="arrow-back-ios-new" label="Back" size={22} onPress={() => goBack("/discover")} />
        <SearchField value={q} onChange={setQ} placeholder="Search" onSubmit={() => setSubmitted(q.trim())} autoFocus={!params.q} />
        <Pressable onPress={() => setSubmitted(q.trim())} accessibilityRole="button" style={styles.goBtn}>
          <Text style={styles.go}>Search</Text>
        </Pressable>
      </View>
      {submitted ? <Tabs tabs={TABS} value={tab} onChange={setTab} scroll /> : null}
      {!submitted ? (
        <Empty icon="search" title="Search Loop" detail="Find videos, creators, sounds and hashtags." />
      ) : !preview ? (
        <Empty icon="search-off" title="Search isn’t available yet" detail="This server doesn’t have search turned on yet." />
      ) : (
        <ScrollView contentContainerStyle={{ padding: 12, gap: 12 }}>
          <PreviewTag />
          {showUsers ? (
            <View style={styles.user}>
              <Pressable style={[styles.user, { flex: 1 }]} onPress={() => router.push({ pathname: "/u/[id]", params: { id: creator.handle } })} accessibilityRole="button">
                <Avatar name={creator.name} size={48} />
                <View style={{ flex: 1 }}>
                  <Text style={styles.handle}>{creator.handle}</Text>
                  <Text style={styles.meta}>{creator.name} · 1.2M followers</Text>
                </View>
              </Pressable>
              <SmallButton label={following ? "Following" : "Follow"} tone={following ? "surface" : "accent"} onPress={() => void eng.toggle("follow", creator.handle)} />
            </View>
          ) : null}
          {tab === "Sounds"
            ? sounds.map((s) => (
                <View key={s.t} style={styles.user}>
                  <View style={styles.soundIcon}>
                    <Icon name="music-note" />
                  </View>
                  <View style={{ flex: 1 }}>
                    <Text style={styles.handle}>{s.t}</Text>
                    <Text style={styles.meta}>
                      {s.a} · {s.uses}
                    </Text>
                  </View>
                </View>
              ))
            : null}
          {tab === "LIVE" ? <Empty icon="sensors" title="No one is LIVE for this search" /> : null}
          {showVideos ? (
            <View style={styles.grid}>
              {results.map((r) => (
                <View key={r.t} style={styles.cell}>
                  <Tile label={r.v} style={styles.tile} onPress={() => router.replace("/feed")} />
                  <Text style={styles.title} numberOfLines={2}>
                    {r.t}
                  </Text>
                  <View style={styles.by}>
                    <Avatar name={r.u} size={18} />
                    <Text style={[styles.meta, { flex: 1 }]} numberOfLines={1}>
                      {r.u}
                    </Text>
                    <Icon name="favorite-border" size={14} tint={color.muted} />
                    <Text style={styles.meta}>{r.l}</Text>
                  </View>
                </View>
              ))}
            </View>
          ) : null}
        </ScrollView>
      )}
    </Screen>
  );
}

const styles = StyleSheet.create({
  top: { flexDirection: "row", alignItems: "center", gap: 8, paddingHorizontal: 6, paddingVertical: 6 },
  goBtn: { minHeight: 44, minWidth: 52, paddingHorizontal: 6, alignItems: "center", justifyContent: "center" },
  go: { fontFamily: font.uiBold, fontSize: 14, color: color.accent },
  user: { flexDirection: "row", alignItems: "center", gap: 12, minHeight: 56 },
  handle: { fontFamily: font.uiBold, fontSize: 15, color: color.text },
  meta: { fontFamily: font.ui, fontSize: 11, color: color.muted },
  soundIcon: { width: 48, height: 48, borderRadius: 8, backgroundColor: color.surface3, alignItems: "center", justifyContent: "center" },
  grid: { flexDirection: "row", flexWrap: "wrap", gap: 10 },
  cell: { width: "48.5%", gap: 6 },
  tile: { aspectRatio: 0.75, borderRadius: 8 },
  title: { fontFamily: font.uiMedium, fontSize: 13, color: color.text },
  by: { flexDirection: "row", alignItems: "center", gap: 6 },
});
