import { unwrap, type Video } from "@loop/api-client";
import { router } from "expo-router";
import { useEffect, useState } from "react";
import { Linking, Pressable, StyleSheet, Text, View } from "react-native";
import { useApi } from "../lib/api";
import { setWatchList, useSound } from "../lib/discover";
import { useEngagement } from "../lib/engagement";
import { creatorLabel, timeAgo } from "../lib/format";
import { color, font } from "../lib/theme";
import { compact, useProfile, useVideoStats } from "../lib/videos";
import { Caption } from "./Caption";
import { FeedPlayer } from "./FeedPlayer";
import { Avatar, Icon, type IconName } from "./ui";

// One full-screen video with the action rail and caption, shared by the
// feed and the Watch screen (a sound's, hashtag's or playlist's videos).
function RailButton({ icon, label, count, tint = color.text, onPress }: { icon: IconName; label: string; count?: string; tint?: string; onPress: () => void }) {
  return (
    <Pressable onPress={onPress} accessibilityRole="button" accessibilityLabel={count ? `${label}, ${count}` : label} style={styles.action} hitSlop={6}>
      <Icon name={icon} size={34} tint={tint} />
      {count ? <Text style={styles.count}>{count}</Text> : null}
    </Pressable>
  );
}

export function Slide({ video, height, active, onComments, onShare, onLongPress }: { video: Video; height: number; active: boolean; onComments: () => void; onShare: () => void; onLongPress: () => void }) {
  const eng = useEngagement();
  const { api, me } = useApi();
  // A Duet or Stitch links to the video it answers (ADR 0047).
  const openOriginal = (id: string) =>
    api
      .GET("/videos/{video_id}", { params: { path: { video_id: id } } })
      .then(unwrap)
      .then((v) => {
        setWatchList([v], 0);
        router.push("/watch");
      })
      .catch(() => undefined);
  const [more, setMore] = useState(false);
  const [paused, setPaused] = useState(false);
  useEffect(() => {
    if (!active) setPaused(false);
  }, [active]);
  const { profile } = useProfile(video.creator_id, { fresh: false });
  const name = profile?.handle ?? creatorLabel(video.creator_id);
  const liked = eng.has("like", video.id);
  const saved = eng.has("save", video.id);
  const following = eng.followState(video.creator_id) !== "none";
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
      {video.playback ? <FeedPlayer videoId={video.id} playback={video.playback} active={active} paused={paused} /> : <Text style={styles.placeholder}>PREPARING VIDEO</Text>}
      <View style={styles.rail}>
        <View style={{ marginBottom: 6 }}>
          <Avatar name={name} src={profile?.photo_url} size={48} />
          {/* Overlay so the button's name is not mixed with the avatar initials. */}
          <Pressable onPress={() => router.push({ pathname: "/u/[id]", params: { id: video.creator_id } })} accessibilityRole="button" accessibilityLabel={`Open ${name}'s profile`} style={styles.avatarHit} />
          {!following && video.creator_id !== me?.id ? (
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
        {video.remix ? (
          <Pressable
            style={styles.sound}
            onPress={() => openOriginal(video.remix!.video_id)}
            accessibilityRole="link"
            accessibilityLabel={video.remix.kind === "stitch" ? "Open the stitched video" : "Open the original of this Duet"}
            hitSlop={6}
          >
            <Icon name={video.remix.kind === "stitch" ? "content-cut" : "view-column"} size={14} />
            <Text style={styles.soundText} numberOfLines={1}>
              {video.remix.kind === "stitch" ? "Stitched from the original" : "Duet with the original"}
            </Text>
          </Pressable>
        ) : null}
        {video.location ? (
          <View style={styles.sound}>
            <Icon name="location-on" size={14} />
            <Text style={styles.soundText} numberOfLines={1}>
              {video.location}
            </Text>
          </View>
        ) : null}
        <Pressable
          style={styles.sound}
          disabled={!video.sound_id}
          onPress={video.sound_id ? () => router.push({ pathname: "/sound/[id]", params: { id: video.sound_id! } }) : undefined}
          accessibilityRole={video.sound_id ? "link" : undefined}
          hitSlop={6}
        >
          <Icon name="music-note" size={16} />
          <SoundLabel id={video.sound_id} fallback={`original sound — ${name}`} />
        </Pressable>
      </View>
    </Pressable>
  );
}

function SoundLabel({ id, fallback }: { id?: string; fallback: string }) {
  const sound = useSound(id);
  return (
    <Text style={styles.soundText} numberOfLines={1}>
      {sound.data?.title ?? fallback}
    </Text>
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
