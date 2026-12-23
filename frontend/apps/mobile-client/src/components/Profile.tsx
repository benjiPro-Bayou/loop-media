import type { Video } from "@loop/api-client";
import { router } from "expo-router";
import { useState, type ReactNode } from "react";
import { ActivityIndicator, Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { color, font } from "../lib/theme";
import { Empty, Tabs, Tile } from "./kit";
import { Avatar, type IconName } from "./ui";

// Shared layout of screens 16 (My profile) and 17 (Creator profile).
export interface ProfileStats {
  following: string;
  followers: string;
  likes: string;
}

export interface ProfileTab {
  key: string;
  icon: IconName;
  videos?: Video[];
  loading?: boolean;
  emptyText?: string;
  /** Loads the next page when the grid is scrolled to its end. */
  more?: () => void;
  /** Design sample tiles in test builds. */
  sample?: { v: string; pin: boolean }[];
}

export function ProfileBody({
  name,
  photo,
  handle,
  verified,
  stats,
  actions,
  bio,
  extra,
  tabs,
  onTab,
  onPeople,
  onVideo,
}: {
  name: string;
  photo?: string | undefined;
  handle: string;
  verified?: boolean;
  stats: ProfileStats;
  actions: ReactNode;
  bio?: string;
  extra?: ReactNode;
  tabs: ProfileTab[];
  onTab?: (key: string) => void;
  /** Opens the followers or following list. */
  onPeople?: (list: "followers" | "following") => void;
  /** Opens a video of the shown tab. */
  onVideo: (videos: Video[], i: number) => void;
}) {
  const [tab, setTab] = useState(tabs[0]!.key);
  const icons = Object.fromEntries(tabs.map((t) => [t.key, t.icon]));
  const { videos = [], sample, loading, more, emptyText = "Nothing here yet", icon } = tabs.find((t) => t.key === tab) ?? tabs[0]!;
  return (
    <ScrollView
      contentContainerStyle={{ paddingBottom: 24 }}
      scrollEventThrottle={200}
      onScroll={({ nativeEvent: e }) => {
        if (e.contentOffset.y + e.layoutMeasurement.height > e.contentSize.height - 400) more?.();
      }}
    >
      <View style={styles.head}>
        <Avatar name={name} src={photo} size={88} />
        <Text style={styles.handle}>
          @{handle}
          {verified ? <Text style={{ color: color.accent }}> ✓</Text> : null}
        </Text>
        <View style={styles.stats}>
          <Stat n={stats.following} l="Following" onPress={onPeople && (() => onPeople("following"))} />
          <Stat n={stats.followers} l="Followers" onPress={onPeople && (() => onPeople("followers"))} />
          <Stat n={stats.likes} l="Likes" />
        </View>
        <View style={styles.actions}>{actions}</View>
        {bio ? <Text style={styles.bio}>{bio}</Text> : null}
        {extra}
      </View>
      <Tabs
        tabs={tabs.map((t) => t.key)}
        value={tab}
        onChange={(t) => {
          setTab(t);
          onTab?.(t);
        }}
        icons={icons}
        stretch
      />
      {videos.length || sample?.length ? (
        <View style={styles.grid}>
          {videos.map((v, i) => (
            <Tile key={v.id} style={styles.cell} cover={v.playback?.thumbnail_url} a11y={v.caption || "Video"} onPress={() => onVideo(videos, i)} />
          ))}
          {sample?.map((g, i) => (
            <Tile key={i} style={styles.cell} label={g.v} pinned={g.pin} onPress={() => router.push("/feed")} />
          ))}
        </View>
      ) : !loading ? (
        <Empty icon={icon} title={emptyText} />
      ) : null}
      {loading ? <ActivityIndicator accessibilityLabel="Loading" color={color.muted} style={{ marginTop: 24 }} /> : null}
    </ScrollView>
  );
}

function Stat({ n, l, onPress }: { n: string; l: string; onPress?: () => void }) {
  return (
    <Pressable style={styles.stat} onPress={onPress} disabled={!onPress} accessibilityRole={onPress ? "button" : undefined}>
      <Text style={styles.statN}>{n}</Text>
      <Text style={styles.statL}>{l}</Text>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  head: { alignItems: "center", paddingHorizontal: 16, paddingTop: 8, paddingBottom: 14, gap: 10 },
  handle: { fontFamily: font.uiBold, fontSize: 15, color: color.text },
  stats: { flexDirection: "row", gap: 28 },
  stat: { alignItems: "center", minWidth: 60 },
  statN: { fontFamily: font.uiBold, fontSize: 17, color: color.text },
  statL: { fontFamily: font.ui, fontSize: 12, color: color.muted },
  actions: { flexDirection: "row", gap: 6, marginTop: 4 },
  bio: { fontFamily: font.ui, fontSize: 13, color: color.text2, textAlign: "center" },
  grid: { flexDirection: "row", flexWrap: "wrap", columnGap: "0.5%", rowGap: 2 },
  cell: { width: "33%", aspectRatio: 0.75 },
});
