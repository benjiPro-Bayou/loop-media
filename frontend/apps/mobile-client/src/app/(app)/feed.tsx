import { unwrap, type Video } from "@loop/api-client";
import { router } from "expo-router";
import { useCallback, useEffect, useRef, useState } from "react";
import { ActivityIndicator, FlatList, type ListViewToken, Pressable, StyleSheet, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { CommentsSheet } from "../../components/CommentsSheet";
import { Slide } from "../../components/FeedSlide";
import { Empty } from "../../components/kit";
import { TabBar } from "../../components/TabBar";
import { Button, Icon, Notice, Screen } from "../../components/ui";
import { OptionsSheet, ReportSheet, ShareSheet, type VideoRef } from "../../components/VideoSheets";
import { useWatchTime } from "../../lib/analytics";
import { useApi } from "../../lib/api";
import { useEngagement } from "../../lib/engagement";
import { creatorLabel } from "../../lib/format";
import { useLanguage } from "../../lib/i18n";
import { color, font } from "../../lib/theme";

// Screen 04 Feed: full-screen vertical paging with cursor pagination, the
// LIVE / Following / For You / search top bar, and the action rail. Only the
// slide on screen plays (HLS from the media pipeline); tap to pause.
const TOP = ["Following", "For You"] as const;
const TOP_KEY = { Following: "feed.following", "For You": "feed.forYou" } as const;

export default function Feed() {
  const { api } = useApi();
  const insets = useSafeAreaInsets();
  const eng = useEngagement();
  const { t: tr } = useLanguage();
  const [tab, setTab] = useState<(typeof TOP)[number]>("For You");
  const [items, setItems] = useState<Video[]>([]);
  const [cursor, setCursor] = useState<string | null | undefined>(undefined);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [height, setHeight] = useState(0);
  const [commentsFor, setCommentsFor] = useState<Video | null>(null);
  const [shareFor, setShareFor] = useState<VideoRef | null>(null);
  const [optionsFor, setOptionsFor] = useState<VideoRef | null>(null);
  const [reportFor, setReportFor] = useState<VideoRef | null>(null);
  const [activeId, setActiveId] = useState<string | null>(null);
  useWatchTime(activeId, "feed");
  const onViewable = useRef(({ viewableItems }: { viewableItems: ListViewToken[] }) => {
    setActiveId((viewableItems[0]?.item as Video | undefined)?.id ?? null);
  }).current;

  const loadMore = useCallback(async () => {
    if (loading || cursor === null) return;
    setLoading(true);
    setError(null);
    try {
      const page = unwrap(await api.GET("/feed", { params: { query: { limit: 10, ...(cursor ? { cursor } : {}) } } }));
      // A ranked scroll can repeat a sponsored video; show each once.
      setItems((prev) => {
        const have = new Set(prev.map((v) => v.id));
        return [...prev, ...page.items.filter((v) => !have.has(v.id))];
      });
      setCursor(page.next_cursor);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setLoading(false);
    }
  }, [api, cursor, loading]);

  useEffect(() => {
    // Not after a failure: that would ask again without a pause.
    if (cursor === undefined && !error) void loadMore();
  }, [cursor, error, loadMore]);

  const ref = (v: Video): VideoRef => ({ id: v.id, creator: creatorLabel(v.creator_id), creatorId: v.creator_id, caption: v.caption });
  const forYou = items.filter((v) => !eng.has("hide", v.id) && !eng.has("block", v.creator_id));
  const data = tab === "For You" ? forYou : forYou.filter((v) => eng.has("follow", v.creator_id));

  return (
    <Screen>
      <View style={{ flex: 1 }} onLayout={(e) => setHeight(e.nativeEvent.layout.height)}>
        {height > 0 ? (
          <FlatList
            data={data}
            keyExtractor={(v, i) => (v.promotion ? `${v.id}:ad:${i}` : v.id)}
            pagingEnabled
            snapToInterval={height}
            decelerationRate="fast"
            showsVerticalScrollIndicator={false}
            onEndReached={() => void loadMore()}
            onEndReachedThreshold={2}
            getItemLayout={(_, index) => ({ length: height, offset: height * index, index })}
            viewabilityConfig={VIEWABILITY}
            onViewableItemsChanged={onViewable}
            windowSize={3}
            renderItem={({ item }) => (
              <Slide
                video={item}
                height={height}
                active={item.id === activeId}
                onComments={() => setCommentsFor(item)}
                onShare={() => setShareFor(ref(item))}
                onLongPress={() => setOptionsFor(ref(item))}
              />
            )}
            ListEmptyComponent={
              <View style={[styles.empty, { height }]}>
                {loading ? (
                  <ActivityIndicator color={color.muted} />
                ) : error ? (
                  <>
                    <Notice title="Could not load the feed" detail={error} />
                    <Button label="Try again" variant="secondary" onPress={() => void loadMore()} />
                  </>
                ) : tab === "Following" ? (
                  <Empty icon="group" title={tr("feed.emptyFollowing")} detail={tr("feed.emptyFollowingDetail")}>
                    <Button label={tr("feed.goForYou")} variant="secondary" onPress={() => setTab("For You")} />
                  </Empty>
                ) : (
                  <>
                    <Text style={styles.emptyText}>No published videos yet.</Text>
                    <Button label="Upload a video" icon="add" onPress={() => router.push("/post")} />
                  </>
                )}
              </View>
            }
          />
        ) : null}
        <View style={[styles.top, { paddingTop: insets.top + 6 }]} pointerEvents="box-none">
          <Pressable onPress={() => router.push("/live/now")} accessibilityRole="button" style={styles.liveBtn}>
            <Text style={styles.liveText}>LIVE</Text>
          </Pressable>
          <View accessibilityRole="tablist" style={styles.tabs}>
            {TOP.map((t) => {
              const on = t === tab;
              return (
                <Pressable key={t} onPress={() => setTab(t)} accessibilityRole="tab" accessibilityState={{ selected: on }} accessibilityLabel={tr(TOP_KEY[t])} style={styles.tabBtn}>
                  <Text style={[styles.tab, { color: on ? color.text : color.text2, fontSize: on ? 17 : 16 }]}>{tr(TOP_KEY[t])}</Text>
                  <View style={[styles.tabLine, { opacity: on ? 1 : 0 }]} aria-hidden />
                </Pressable>
              );
            })}
          </View>
          <Pressable onPress={() => router.push("/search")} accessibilityRole="button" accessibilityLabel="Search" style={styles.searchBtn} hitSlop={6}>
            <Icon name="search" size={26} />
          </Pressable>
        </View>
      </View>
      <TabBar />
      <CommentsSheet video={commentsFor} onClose={() => setCommentsFor(null)} />
      <ShareSheet video={shareFor} onClose={() => setShareFor(null)} onReport={() => { setReportFor(shareFor); setShareFor(null); }} />
      <OptionsSheet video={optionsFor} onClose={() => setOptionsFor(null)} onReport={() => { setReportFor(optionsFor); setOptionsFor(null); }} />
      <ReportSheet video={reportFor} onClose={() => setReportFor(null)} />
    </Screen>
  );
}

const VIEWABILITY = { itemVisiblePercentThreshold: 60 };

const styles = StyleSheet.create({
  top: { position: "absolute", left: 0, right: 0, top: 0, flexDirection: "row", alignItems: "center", paddingHorizontal: 14 },
  liveBtn: { backgroundColor: color.live, borderRadius: 6, paddingHorizontal: 7, paddingVertical: 3, minHeight: 24, justifyContent: "center" },
  liveText: { fontFamily: font.uiBold, fontSize: 11, color: color.onAccent, letterSpacing: 0.5 },
  tabs: { flex: 1, flexDirection: "row", justifyContent: "center", gap: 10 },
  tabBtn: { alignItems: "center", paddingHorizontal: 6, minHeight: 44, justifyContent: "center" },
  tab: { fontFamily: font.uiBold },
  tabLine: { width: 24, height: 3, borderRadius: 2, backgroundColor: color.text, marginTop: 4 },
  searchBtn: { minWidth: 44, minHeight: 44, alignItems: "flex-end", justifyContent: "center" },
  slide: { backgroundColor: color.surface, justifyContent: "center", alignItems: "center", borderBottomWidth: 1, borderBottomColor: color.bg },
  placeholder: { fontFamily: "monospace", fontSize: 11, letterSpacing: 2, color: color.muted },
  rail: { position: "absolute", right: 10, bottom: 24, alignItems: "center", gap: 14 },
  avatarHit: { position: "absolute", top: 0, left: 0, width: 48, height: 48, borderRadius: 24 },
  follow: { position: "absolute", bottom: -10, alignSelf: "center", width: 24, height: 24, borderRadius: 12, backgroundColor: color.live, alignItems: "center", justifyContent: "center" },
  action: { alignItems: "center", minWidth: 44, minHeight: 44, justifyContent: "center" },
  count: { fontFamily: font.uiBold, fontSize: 12, color: color.text, marginTop: 2 },
  disc: { width: 40, height: 40, borderRadius: 20, backgroundColor: "#2a2826", alignItems: "center", justifyContent: "center", borderWidth: 6, borderColor: "#1b1a18" },
  discInner: { width: 12, height: 12, borderRadius: 6, backgroundColor: color.muted2 },
  caption: { position: "absolute", left: 14, right: 84, bottom: 20, gap: 6 },
  creator: { fontFamily: font.uiBold, fontSize: 15, color: color.text },
  time: { fontFamily: font.ui, fontSize: 13, color: color.text2 },
  learn: { flexDirection: "row", alignItems: "center", alignSelf: "flex-start", gap: 6, minHeight: 32, paddingHorizontal: 12, borderRadius: 8, backgroundColor: "rgba(255,255,255,0.16)" },
  learnText: { fontFamily: font.uiBold, fontSize: 13, color: color.text },
  captionText: { fontFamily: font.ui, fontSize: 14, lineHeight: 20, color: color.text },
  more: { fontFamily: font.uiBold, fontSize: 14, color: color.text2 },
  sound: { flexDirection: "row", alignItems: "center", gap: 6 },
  soundText: { fontFamily: font.ui, fontSize: 13, color: color.text, flex: 1 },
  empty: { alignItems: "center", justifyContent: "center", gap: 16, padding: 24 },
  emptyText: { fontFamily: font.ui, color: color.muted, fontSize: 15 },
});
