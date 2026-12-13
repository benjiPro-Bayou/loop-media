import type { Video } from "@loop/api-client";
import { router } from "expo-router";
import { useState } from "react";
import { ActivityIndicator, Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Chip, Empty, IconButton, PreviewTag, Tile } from "../../components/kit";
import { TabBar } from "../../components/TabBar";
import { Icon, Screen } from "../../components/ui";
import { preview } from "../../lib/preview";
import { setWatchList, useHashtagVideos, useSoundVideos, useTrends, type Sound } from "../../lib/discover";
import { compact } from "../../lib/videos";
import { color, font, radius } from "../../lib/theme";

// Screen 07 Discover: search entry, campaign banner, categories and
// trending hashtags and sounds of the last 7 days, each with a row of
// videos (GET /discover/trends, ADR 0041). Tapping a hashtag searches it;
// tapping a sound opens its page. A category searches its hashtag.
const CATS = ["Trending", "Music", "Food", "Sports", "Gaming", "Beauty", "DIY"];

export default function Discover() {
  const insets = useSafeAreaInsets();
  const [cat, setCat] = useState("Trending");
  const trends = useTrends();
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
            <Chip
              key={c}
              label={c}
              selected={c === cat}
              onPress={() => {
                setCat(c);
                if (c !== "Trending") router.push({ pathname: "/search", params: { q: `#${c.toLowerCase()}` } });
              }}
            />
          ))}
        </ScrollView>
        {trends.data.hashtags.length || trends.data.sounds.length ? (
          <>
            {trends.data.hashtags.map((t) => (
              <HashtagTrend key={t.tag} tag={t.tag} count={t.video_count} />
            ))}
            {trends.data.sounds.map((s) => (
              <SoundTrend key={s.id} sound={s} />
            ))}
          </>
        ) : trends.loading ? (
          <ActivityIndicator color={color.muted} style={{ marginTop: 24 }} />
        ) : (
          <Empty
            icon="trending-up"
            title={trends.failed ? "Trends didn’t load" : "No trends this week"}
            detail={trends.failed ? "Check your connection and try again." : "Hashtags and sounds used in this week’s videos show up here."}
          />
        )}
      </ScrollView>
      <TabBar />
    </Screen>
  );
}

function TrendHead({ icon, title, sub, count, onPress }: { icon: "tag" | "music-note"; title: string; sub: string; count: string; onPress: () => void }) {
  return (
    <Pressable style={styles.trend} onPress={onPress} accessibilityRole="button" accessibilityLabel={`${title}, ${sub}, ${count}`}>
      <View style={styles.hash}>
        <Icon name={icon} size={18} />
      </View>
      <View style={{ flex: 1 }}>
        <Text style={styles.tag} numberOfLines={1}>
          {title}
        </Text>
        <Text style={styles.sub}>{sub}</Text>
      </View>
      <View style={styles.views}>
        <Text style={styles.viewsText}>{count}</Text>
      </View>
    </Pressable>
  );
}

function TrendRow({ videos }: { videos: Video[] }) {
  return (
    <View style={styles.row}>
      {[0, 1, 2, 3].map((i) => {
        const v = videos[i];
        return (
          <Tile
            key={v?.id ?? i}
            style={styles.tile}
            cover={v?.playback?.thumbnail_url}
            a11y={v?.caption || "Video"}
            onPress={
              v
                ? () => {
                    setWatchList(videos, i);
                    router.push("/watch");
                  }
                : undefined
            }
          />
        );
      })}
    </View>
  );
}

function HashtagTrend({ tag, count }: { tag: string; count: number }) {
  const videos = useHashtagVideos(tag);
  return (
    <View style={{ marginBottom: 18 }}>
      <TrendHead icon="tag" title={tag} sub="Trending hashtag" count={`${compact(count)} videos`} onPress={() => router.push({ pathname: "/search", params: { q: `#${tag}` } })} />
      <TrendRow videos={videos.data} />
    </View>
  );
}

function SoundTrend({ sound }: { sound: Sound }) {
  const videos = useSoundVideos(sound.id, 4);
  return (
    <View style={{ marginBottom: 18 }}>
      <TrendHead icon="music-note" title={sound.title} sub="Trending sound" count={`${compact(sound.video_count)} videos`} onPress={() => router.push({ pathname: "/sound/[id]", params: { id: sound.id } })} />
      <TrendRow videos={videos.data} />
    </View>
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
