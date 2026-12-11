import { unwrap, type Video } from "@loop/api-client";
import { router } from "expo-router";
import { useCallback, useEffect, useRef, useState } from "react";
import { ActivityIndicator, FlatList, Linking, type ListViewToken, Pressable, StyleSheet, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Caption } from "../../components/Caption";
import { CommentsSheet } from "../../components/CommentsSheet";
import { FeedPlayer } from "../../components/FeedPlayer";
import { Empty } from "../../components/kit";
import { TabBar } from "../../components/TabBar";
import { Avatar, Button, Icon, Notice, Screen, type IconName } from "../../components/ui";
import { OptionsSheet, ReportSheet, ShareSheet, type VideoRef } from "../../components/VideoSheets";
import { useWatchTime } from "../../lib/analytics";
import { useApi } from "../../lib/api";
import { useEngagement } from "../../lib/engagement";
import { compact, useProfile, useVideoStats } from "../../lib/videos";
import { creatorLabel, timeAgo } from "../../lib/format";
import { color, font } from "../../lib/theme";

// Screen 04 Feed: full-screen vertical paging with cursor pagination, the
// LIVE / Following / For You / search top bar, and the action rail. Only the
// slide on screen plays (HLS from the media pipeline); tap to pause.
const TOP = ["Following", "For You"] as const;

export default function Feed() {
  const { api } = useApi();
  const insets = useSafeAreaInsets();
  const eng = useEngagement();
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
    try {
      const page = unwrap(await api.GET("/feed", { params: { query: { limit: 10, ...(cursor ? { cursor } : {}) } } }));
      setItems((prev) => [...prev, ...page.items]);
      setCursor(page.next_cursor);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setLoading(false);
    }
  }, [api, cursor, loading]);

  useEffect(() => {
    if (cursor === undefined) void loadMore();
  }, [cursor, loadMore]);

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
                  <Notice title="Could not load the feed" detail={error} />
                ) : tab === "Following" ? (
                  <Empty icon="group" title="Nothing from people you follow yet" detail="Follow creators from For You and their new videos show up here.">
                    <Button label="Go to For You" variant="secondary" onPress={() => setTab("For You")} />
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
                <Pressable key={t} onPress={() => setTab(t)} accessibilityRole="tab" accessibilityState={{ selected: on }} accessibilityLabel={t} style={styles.tabBtn}>
                  <Text style={[styles.tab, { color: on ? color.text : color.text2, fontSize: on ? 17 : 16 }]}>{t}</Text>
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

function RailButton({ icon, label, count, tint = color.text, onPress }: { icon: IconName; label: string; count?: string; tint?: string; onPress: () => void }) {
  return (
    <Pressable onPress={onPress} accessibilityRole="button" accessibilityLabel={count ? `${label}, ${count}` : label} style={styles.action} hitSlop={6}>
      <Icon name={icon} size={34} tint={tint} />
      {count ? <Text style={styles.count}>{count}</Text> : null}
    </Pressable>
  );
}

const VIEWABILITY = { itemVisiblePercentThreshold: 60 };

function Slide({ video, height, active, onComments, onShare, onLongPress }: { video: Video; height: number; active: boolean; onComments: () => void; onShare: () => void; onLongPress: () => void }) {
  const eng = useEngagement();
  const [more, setMore] = useState(false);
  const [paused, setPaused] = useState(false);
  useEffect(() => {
    if (!active) setPaused(false);
  }, [active]);
  const { profile } = useProfile(video.creator_id, { fresh: false });
  const name = profile?.handle ?? creatorLabel(video.creator_id);
  const liked = eng.has("like", video.id);
  const saved = eng.has("save", video.id);
  const following = eng.has("follow", video.creator_id);
  const stats = useVideoStats(video.id);
  const long = video.caption.length > 90;
  return (
    <Pressable
      style={[styles.slide, { height }]}
      onPress={video.playback ? () => setPaused((p) => !p) : undefined}
      onLongPress={onLongPress}
      delayLongPress={350}
      accessibilityLabel={`Video by ${name}`}
      accessibilityState={video.playback ? { selected: !paused } : undefined}
      accessibilityHint={video.playback ? "Tap to pause or play. Long press for more options" : "Long press for more options"}
    >
      {video.playback ? <FeedPlayer playback={video.playback} active={active} paused={paused} /> : <Text style={styles.placeholder}>PREPARING VIDEO</Text>}
      <View style={styles.rail}>
        <View style={{ marginBottom: 6 }}>
          <Avatar name={name} size={48} />
          {/* Overlay so the button's name is not mixed with the avatar initials. */}
          <Pressable onPress={() => router.push({ pathname: "/u/[id]", params: { id: video.creator_id } })} accessibilityRole="button" accessibilityLabel={`Open ${name}'s profile`} style={styles.avatarHit} />
          {!following ? (
            <Pressable onPress={() => void eng.toggle("follow", video.creator_id, true)} accessibilityRole="button" accessibilityLabel={`Follow ${name}`} style={styles.follow} hitSlop={8}>
              <Icon name="add" size={14} tint={color.text} />
            </Pressable>
          ) : null}
        </View>
        <RailButton icon="favorite" label={liked ? "Unlike" : "Like"} count={stats ? compact(stats.likes) : undefined} tint={liked ? color.live : color.text} onPress={() => void eng.toggle("like", video.id)} />
        <RailButton icon="chat-bubble" label="Comments" count={stats ? compact(stats.comments) : undefined} onPress={onComments} />
        <RailButton icon="bookmark" label={saved ? "Remove from saved" : "Save"} count={stats ? compact(stats.saves) : undefined} tint={saved ? "#f2c14e" : color.text} onPress={() => void eng.toggle("save", video.id)} />
        <RailButton icon="reply" label="Share" onPress={onShare} />
        <View style={styles.disc} accessibilityRole="image" accessibilityLabel="Original sound">
          <View style={styles.discInner} />
        </View>
      </View>
      <View style={styles.caption}>
        <Text style={styles.creator}>
          {name}
          <Text style={styles.time}> · {video.promotion ? "Sponsored" : timeAgo(video.published_at ?? video.created_at)}</Text>
        </Text>
        {video.promotion ? (
          <Pressable
            onPress={() => void Linking.openURL(video.promotion!.landing_url)}
            accessibilityRole="link"
            accessibilityLabel={`Learn more about ${video.promotion.advertiser_name}`}
            style={styles.learn}
            hitSlop={8}
          >
            <Text style={styles.learnText}>Learn more</Text>
            <Icon name="open-in-new" size={14} />
          </Pressable>
        ) : null}
        {video.caption ? (
          <Text onPress={long ? () => setMore((m) => !m) : undefined}>
            <Caption text={video.caption} style={styles.captionText} numberOfLines={more ? undefined : 2} />
            {long && !more ? <Text style={styles.more}> more</Text> : null}
          </Text>
        ) : null}
        <View style={styles.sound}>
          <Icon name="music-note" size={16} />
          <Text style={styles.soundText} numberOfLines={1}>
            original sound — {name}
          </Text>
        </View>
      </View>
    </Pressable>
  );
}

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
