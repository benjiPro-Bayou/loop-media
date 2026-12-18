import type { Video } from "@loop/api-client";
import { router } from "expo-router";
import { useState, type ReactNode } from "react";
import { ActivityIndicator, ScrollView, StyleSheet, Text, View } from "react-native";
import { color, font } from "../lib/theme";
import { Empty, Tabs, Tile } from "./kit";
import { Avatar, type IconName } from "./ui";

// Shared layout of screens 16 (My profile) and 17 (Creator profile).
export interface ProfileStats {
  following: string;
  followers: string;
  likes: string;
}

export function ProfileBody({
  name,
  handle,
  verified,
  stats,
  actions,
  bio,
  extra,
  tabs,
  videos,
  sample,
  loading,
  emptyText,
  onVideo,
}: {
  name: string;
  handle: string;
  verified?: boolean;
  stats: ProfileStats;
  actions: ReactNode;
  bio?: string;
  extra?: ReactNode;
  tabs: { key: string; icon: IconName }[];
  videos: Video[];
  sample?: { v: string; pin: boolean }[];
  loading?: boolean;
  emptyText: string;
  /** Opens the i-th video; default goes to the feed. */
  onVideo?: (i: number) => void;
}) {
  const [tab, setTab] = useState(tabs[0]!.key);
  const icons = Object.fromEntries(tabs.map((t) => [t.key, t.icon]));
  const first = tab === tabs[0]!.key;
  return (
    <ScrollView contentContainerStyle={{ paddingBottom: 24 }}>
      <View style={styles.head}>
        <Avatar name={name} size={88} />
        <Text style={styles.handle}>
          @{handle}
          {verified ? <Text style={{ color: color.accent }}> ✓</Text> : null}
        </Text>
        <View style={styles.stats}>
          <Stat n={stats.following} l="Following" />
          <Stat n={stats.followers} l="Followers" />
          <Stat n={stats.likes} l="Likes" />
        </View>
        <View style={styles.actions}>{actions}</View>
        {bio ? <Text style={styles.bio}>{bio}</Text> : null}
        {extra}
      </View>
      <Tabs tabs={tabs.map((t) => t.key)} value={tab} onChange={setTab} icons={icons} stretch />
      {first && loading ? <ActivityIndicator color={color.muted} style={{ marginTop: 24 }} /> : null}
      {first && (videos.length || sample?.length) ? (
        <View style={styles.grid}>
          {videos.map((v, i) => (
            <Tile key={v.id} style={styles.cell} cover={v.playback?.thumbnail_url} a11y={v.caption || "Video"} onPress={() => (onVideo ? onVideo(i) : router.push("/feed"))} />
          ))}
          {sample?.map((g, i) => (
            <Tile key={i} style={styles.cell} label={g.v} pinned={g.pin} onPress={() => router.push("/feed")} />
          ))}
        </View>
      ) : !loading || !first ? (
        <Empty icon={tabs.find((t) => t.key === tab)!.icon} title={first ? emptyText : "Nothing here yet"} />
      ) : null}
    </ScrollView>
  );
}

function Stat({ n, l }: { n: string; l: string }) {
  return (
    <View style={styles.stat}>
      <Text style={styles.statN}>{n}</Text>
      <Text style={styles.statL}>{l}</Text>
    </View>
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
