import { router, useLocalSearchParams } from "expo-router";
import { useState } from "react";
import { Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { Header, IconButton, PreviewTag, SmallButton } from "../../../components/kit";
import { ProfileBody } from "../../../components/Profile";
import { ProfileExtras } from "../../../components/ProfileExtras";
import { setWatchList } from "../../../lib/discover";
import { Icon, Screen } from "../../../components/ui";
import { useProfileView } from "../../../lib/analytics";
import { useApi } from "../../../lib/api";
import { useEngagement } from "../../../lib/engagement";
import { openConversation } from "../../../lib/inbox";
import { creatorLabel } from "../../../lib/format";
import { creator, grid, preview } from "../../../lib/preview";
import { color, font, radius } from "../../../lib/theme";
import { compact, useCreatorVideos, useProfile } from "../../../lib/videos";

// Screen 17 Creator profile. Name, counts, bio, link and follow state come
// from /users/{id}, videos from /users/{id}/videos, playlists from
// /users/{id}/playlists (ADR 0041). Test builds show the design's sample
// creator for sample links (ids that are not UUIDs).
const UUID = /^[0-9a-f-]{36}$/i;

export default function CreatorProfile() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const eng = useEngagement();
  const { api } = useApi();
  const [notice, setNotice] = useState<string | null>(null);
  const real = UUID.test(id ?? "");
  const sample = !real && preview;
  const { videos, loading } = useCreatorVideos(real ? id : undefined);
  const { profile, followers: liveFollowers } = useProfile(real ? id : undefined);
  useProfileView(real ? id : undefined);
  const name = sample ? creator.name : (profile?.display_name ?? creatorLabel(id ?? ""));
  const handle = sample ? creator.handle : (profile?.handle ?? creatorLabel(id ?? ""));
  const following = eng.has("follow", id ?? "");
  const followers = sample ? (creator.followers + (following ? 1 : 0)).toLocaleString("en-US") : profile ? compact(liveFollowers) : "–";
  return (
    <Screen>
      <Header
        title={name}
        right={
          <>
            <IconButton icon="notifications-none" label="Post notifications" />
            <IconButton icon="more-horiz" label="More" onPress={() => router.push({ pathname: "/report", params: { creator: handle, ...(real ? { creatorId: id } : {}), reason: "Something else" } })} />
          </>
        }
      />
      {sample ? <PreviewTag /> : null}
      {notice ? (
        <Text style={styles.notice} accessibilityRole="alert">
          {notice}
        </Text>
      ) : null}
      <ProfileBody
        name={name}
        handle={handle}
        verified={sample}
        stats={
          sample
            ? { following: creator.following, followers, likes: creator.likes }
            : profile
              ? { following: compact(profile.following_count), followers, likes: compact(profile.likes_count) }
              : { following: "–", followers: "–", likes: "–" }
        }
        bio={sample ? creator.bio : profile?.bio || undefined}
        actions={
          <>
            <SmallButton label={following ? "Following" : "Follow"} tone={following ? "surface" : "accent"} onPress={() => void eng.toggle("follow", id ?? "")} style={{ minWidth: 110 }} />
            <SmallButton
              label="Message"
              onPress={() => {
                if (!real) return router.push({ pathname: "/dm/[id]", params: { id: handle } });
                openConversation(api, id!)
                  .then((conv) => router.push({ pathname: "/dm/[id]", params: { id: conv } }))
                  .catch(() => setNotice("You can’t message this account."));
              }}
              style={{ minWidth: 110 }}
            />
            <SmallButton label="" a11yLabel="Suggested accounts" icon="expand-more" />
          </>
        }
        extra={
          sample ? (
            <>
              <View style={styles.link}>
                <Icon name="link" size={16} />
                <Text style={styles.linkText}>{creator.link}</Text>
              </View>
              <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={{ gap: 6 }}>
                {creator.playlists.map((p) => (
                  <Pressable key={p} style={styles.playlist} accessibilityRole="button" accessibilityLabel={`Playlist ${p}`}>
                    <Icon name="playlist-play" size={18} />
                    <Text style={styles.playlistText}>{p}</Text>
                  </Pressable>
                ))}
              </ScrollView>
            </>
          ) : real ? (
            <ProfileExtras userId={id} link={profile?.link} />
          ) : null
        }
        onVideo={(i) => {
          setWatchList(videos, i);
          router.push("/watch");
        }}
        tabs={[
          { key: "Videos", icon: "grid-view" },
          { key: "Reposts", icon: "repeat" },
          { key: "Tagged", icon: "assignment-ind" },
        ]}
        videos={videos}
        sample={sample ? grid.slice(0, 2) : undefined}
        loading={loading}
        emptyText={profile?.private_account && !following && !videos.length ? "This account is private. Follow it to see its videos." : "No videos yet"}
      />
    </Screen>
  );
}

const styles = StyleSheet.create({
  notice: { fontFamily: font.ui, fontSize: 13, color: color.live, textAlign: "center", paddingVertical: 6 },
  link: { flexDirection: "row", alignItems: "center", gap: 6 },
  linkText: { fontFamily: font.uiBold, fontSize: 13, color: color.text },
  playlist: { flexDirection: "row", alignItems: "center", gap: 6, backgroundColor: color.surface3, borderRadius: radius.sm, paddingHorizontal: 12, minHeight: 36 },
  playlistText: { fontFamily: font.uiBold, fontSize: 12, color: color.text },
});
