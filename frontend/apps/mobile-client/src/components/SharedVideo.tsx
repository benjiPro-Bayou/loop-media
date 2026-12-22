import { unwrap, type Video } from "@loop/api-client";
import { router } from "expo-router";
import { useEffect, useState } from "react";
import { Pressable, StyleSheet, Text, View } from "react-native";
import { useApi } from "../lib/api";
import { setWatchList } from "../lib/discover";
import { color, font, radius } from "../lib/theme";
import { useProfile } from "../lib/videos";
import { Tile } from "./kit";
import { Icon } from "./ui";

/** A video someone sent in a chat (ADR 0067). It opens in the player. */
export function SharedVideo({ id, mine }: { id: string; mine: boolean }) {
  const { api } = useApi();
  // null: deleted, private or blocked since.
  const [video, setVideo] = useState<Video | null>();
  const { profile } = useProfile(video?.creator_id, { fresh: false });
  useEffect(() => {
    let live = true;
    api
      .GET("/videos/{video_id}", { params: { path: { video_id: id } } })
      .then((r) => live && setVideo(unwrap(r)))
      .catch(() => live && setVideo(null));
    return () => {
      live = false;
    };
  }, [api, id]);
  const side = mine ? styles.mine : undefined;
  if (video === null) {
    return (
      <View style={[styles.gone, side]}>
        <Text style={styles.caption}>This video isn’t available.</Text>
      </View>
    );
  }
  const open = () => {
    if (!video) return;
    setWatchList([video], 0);
    router.push("/watch");
  };
  return (
    <Pressable style={[styles.card, side]} onPress={open} disabled={!video} accessibilityRole="button" accessibilityLabel={profile ? `Shared video by @${profile.handle}` : "Shared video"}>
      <Tile style={styles.tile} cover={video?.playback?.thumbnail_url}>
        <View style={styles.play}>
          <Icon name="play-arrow" size={36} />
        </View>
      </Tile>
      <View style={{ padding: 8 }}>
        <Text style={styles.name} numberOfLines={1}>
          {profile ? `@${profile.handle}` : " "}
        </Text>
        {video?.caption ? (
          <Text style={styles.caption} numberOfLines={1}>
            {video.caption}
          </Text>
        ) : null}
      </View>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  card: { width: 170, backgroundColor: color.surface3, borderRadius: radius.md, overflow: "hidden", alignSelf: "flex-start" },
  mine: { alignSelf: "flex-end" },
  gone: { backgroundColor: color.surface3, borderRadius: radius.md, padding: 12, alignSelf: "flex-start" },
  tile: { width: "100%", aspectRatio: 0.85, justifyContent: "center" },
  play: { alignSelf: "center" },
  name: { fontFamily: font.uiBold, fontSize: 12, color: color.text },
  caption: { fontFamily: font.ui, fontSize: 12, color: color.text2 },
});
