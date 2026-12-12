import { router } from "expo-router";
import { useState } from "react";
import { Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Chip, Empty, IconButton, PreviewTag, Tile } from "../../components/kit";
import { TabBar } from "../../components/TabBar";
import { Icon, Screen } from "../../components/ui";
import { preview, trends } from "../../lib/preview";
import { color, font, radius } from "../../lib/theme";

// Screen 07 Discover: search entry, campaign banner, categories and
// trending hashtags and sounds, each with a row of videos. Trends come from
// the search service; until it exists, test builds show sample trends.
const CATS = ["Trending", "Music", "Food", "Sports", "Gaming", "Beauty", "DIY"];

export default function Discover() {
  const insets = useSafeAreaInsets();
  const [cat, setCat] = useState("Trending");
  return (
    <Screen style={{ paddingTop: insets.top }}>
      <View style={styles.top}>
        <Pressable style={styles.search} onPress={() => router.push("/search")} accessibilityRole="search" accessibilityLabel="Search">
          <Icon name="search" size={20} tint={color.muted} />
          <Text style={styles.searchText}>Search</Text>
        </Pressable>
        <IconButton icon="storefront" label="Shop" onPress={() => router.push("/shop")} />
        <IconButton icon="qr-code-scanner" label="Scan a Loop code" onPress={() => router.push("/camera")} />
      </View>
      <ScrollView contentContainerStyle={{ paddingBottom: 24 }}>
        {preview ? (
          <View style={styles.banner}>
            <PreviewTag />
            <Text style={styles.bannerKicker}>CAMPAIGN BANNER</Text>
            <Text style={styles.bannerTitle}>#LoopChallenge week 3</Text>
          </View>
        ) : null}
        <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.cats}>
          {CATS.map((c) => (
            <Chip key={c} label={c} selected={c === cat} onPress={() => setCat(c)} />
          ))}
        </ScrollView>
        {preview ? (
          trends.map((t) => (
            <View key={t.tag} style={{ marginBottom: 18 }}>
              <Pressable style={styles.trend} onPress={() => router.push({ pathname: "/search", params: { q: t.tag } })} accessibilityRole="button">
                <View style={styles.hash}>
                  <Icon name={t.sub.includes("sound") ? "music-note" : "tag"} size={18} />
                </View>
                <View style={{ flex: 1 }}>
                  <Text style={styles.tag}>{t.tag}</Text>
                  <Text style={styles.sub}>{t.sub}</Text>
                </View>
                <View style={styles.views}>
                  <Text style={styles.viewsText}>{t.views}</Text>
                </View>
              </Pressable>
              <View style={styles.row}>
                {[0, 1, 2, 3].map((i) => (
                  <Tile key={i} style={styles.tile} onPress={() => router.replace("/feed")} />
                ))}
              </View>
            </View>
          ))
        ) : (
          <Empty icon="trending-up" title="Trends show up here" detail="Trending hashtags and sounds appear once this server has search turned on." />
        )}
      </ScrollView>
      <TabBar />
    </Screen>
  );
}

const styles = StyleSheet.create({
  top: { flexDirection: "row", alignItems: "center", gap: 8, paddingHorizontal: 14, paddingVertical: 8 },
  search: { flex: 1, flexDirection: "row", alignItems: "center", gap: 8, backgroundColor: color.surface3, borderRadius: radius.sm, paddingHorizontal: 12, minHeight: 40 },
  searchText: { fontFamily: font.ui, fontSize: 14, color: color.muted },
  banner: { marginHorizontal: 14, marginTop: 6, height: 130, borderRadius: radius.lg, backgroundColor: color.surface2, padding: 14, justifyContent: "flex-end", gap: 4 },
  bannerKicker: { fontFamily: "monospace", fontSize: 9, letterSpacing: 1.5, color: color.text2 },
  bannerTitle: { fontFamily: font.display, fontSize: 20, color: color.text },
  cats: { gap: 8, paddingHorizontal: 14, paddingVertical: 14 },
  trend: { flexDirection: "row", alignItems: "center", gap: 10, paddingHorizontal: 14, minHeight: 48 },
  hash: { width: 32, height: 32, borderRadius: 16, backgroundColor: color.surface3, alignItems: "center", justifyContent: "center" },
  tag: { fontFamily: font.uiBold, fontSize: 14, color: color.text },
  sub: { fontFamily: font.ui, fontSize: 11, color: color.muted },
  views: { backgroundColor: color.surface3, borderRadius: radius.sm, paddingHorizontal: 8, paddingVertical: 4 },
  viewsText: { fontFamily: font.uiBold, fontSize: 11, color: color.text },
  row: { flexDirection: "row", gap: 3, paddingHorizontal: 14, marginTop: 8 },
  tile: { flex: 1, aspectRatio: 0.75, borderRadius: 4 },
});
