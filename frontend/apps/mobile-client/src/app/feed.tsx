import { unwrap, type Video } from "@loop/api-client";
import { Redirect, router } from "expo-router";
import { useCallback, useEffect, useState } from "react";
import { ActivityIndicator, FlatList, Pressable, StyleSheet, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Caption } from "../components/Caption";
import { CommentsSheet } from "../components/CommentsSheet";
import { TabBar } from "../components/TabBar";
import { Avatar, Button, Icon, Notice, Screen } from "../components/ui";
import { useApi } from "../lib/api";
import { useAuth } from "../lib/auth";
import { creatorLabel, timeAgo } from "../lib/format";
import { color, font } from "../lib/theme";

// Screen 04 Feed: full-screen vertical paging with cursor pagination.
// Playback, counts, likes, saves, shares, LIVE, Following and search wait
// for their APIs (media pipeline S7, engagement S6, live phase).
export default function Feed() {
  const { signedIn } = useAuth();
  const { api } = useApi();
  const insets = useSafeAreaInsets();
  const [items, setItems] = useState<Video[]>([]);
  const [cursor, setCursor] = useState<string | null | undefined>(undefined);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [height, setHeight] = useState(0);
  const [commentsFor, setCommentsFor] = useState<Video | null>(null);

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
    if (signedIn && cursor === undefined) void loadMore();
  }, [signedIn, cursor, loadMore]);

  if (!signedIn) return <Redirect href="/" />;
  return (
    <Screen>
      <View style={{ flex: 1 }} onLayout={(e) => setHeight(e.nativeEvent.layout.height)}>
        {height > 0 ? (
          <FlatList
            data={items}
            keyExtractor={(v) => v.id}
            pagingEnabled
            snapToInterval={height}
            decelerationRate="fast"
            showsVerticalScrollIndicator={false}
            onEndReached={() => void loadMore()}
            onEndReachedThreshold={2}
            getItemLayout={(_, index) => ({ length: height, offset: height * index, index })}
            renderItem={({ item }) => <Slide video={item} height={height} onComments={() => setCommentsFor(item)} />}
            ListEmptyComponent={
              <View style={[styles.empty, { height }]}>
                {loading ? (
                  <ActivityIndicator color={color.muted} />
                ) : error ? (
                  <Notice title="Could not load the feed" detail={error} />
                ) : (
                  <>
                    <Text style={styles.emptyText}>No published videos yet.</Text>
                    <Button label="Post a video" icon="add" onPress={() => router.push("/post")} />
                  </>
                )}
              </View>
            }
          />
        ) : null}
        <View style={[styles.top, { paddingTop: insets.top + 8 }]} pointerEvents="box-none">
          <View accessibilityRole="tablist" style={{ alignItems: "center" }}>
            <Text style={styles.tab} accessibilityRole="tab" accessibilityState={{ selected: true }}>
              For You
            </Text>
            <View style={styles.tabLine} accessibilityElementsHidden importantForAccessibility="no" aria-hidden />
          </View>
        </View>
      </View>
      <TabBar />
      <CommentsSheet video={commentsFor} onClose={() => setCommentsFor(null)} />
    </Screen>
  );
}

function Slide({ video, height, onComments }: { video: Video; height: number; onComments: () => void }) {
  const name = creatorLabel(video.creator_id);
  return (
    <View style={[styles.slide, { height }]} accessibilityLabel={`Video by ${name}`}>
      <Text style={styles.placeholder}>VERTICAL VIDEO 9:16</Text>
      <View style={styles.rail}>
        <Avatar name={name} size={48} />
        <Pressable onPress={onComments} accessibilityRole="button" accessibilityLabel="Comments" style={styles.action} hitSlop={6}>
          <Icon name="chat-bubble" size={34} />
        </Pressable>
      </View>
      <View style={styles.caption}>
        <Text style={styles.creator}>
          {name}
          <Text style={styles.time}> · {timeAgo(video.published_at ?? video.created_at)}</Text>
        </Text>
        {video.caption ? <Caption text={video.caption} style={styles.captionText} numberOfLines={3} /> : null}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  top: { position: "absolute", left: 0, right: 0, top: 0, alignItems: "center" },
  tab: { fontFamily: font.uiBold, fontSize: 17, color: color.text },
  tabLine: { width: 24, height: 3, borderRadius: 2, backgroundColor: color.text, marginTop: 6 },
  slide: { backgroundColor: color.surface, justifyContent: "center", alignItems: "center", borderBottomWidth: 1, borderBottomColor: color.bg },
  placeholder: { fontFamily: "monospace", fontSize: 11, letterSpacing: 2, color: color.muted },
  rail: { position: "absolute", right: 12, bottom: 150, alignItems: "center", gap: 22 },
  action: { alignItems: "center", minWidth: 44, minHeight: 44, justifyContent: "center" },
  caption: { position: "absolute", left: 16, right: 84, bottom: 20, gap: 6 },
  creator: { fontFamily: font.uiBold, fontSize: 15, color: color.text },
  time: { fontFamily: font.ui, fontSize: 13, color: color.text2 },
  captionText: { fontFamily: font.ui, fontSize: 14, lineHeight: 20, color: color.text },
  empty: { alignItems: "center", justifyContent: "center", gap: 16, padding: 24 },
  emptyText: { fontFamily: font.ui, color: color.muted, fontSize: 15 },
});
