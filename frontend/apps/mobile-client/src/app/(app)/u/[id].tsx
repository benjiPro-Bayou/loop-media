import { router, useLocalSearchParams } from "expo-router";
import { useState } from "react";
import { Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { Header, Group, IconButton, PreviewTag, Row, Sheet, SmallButton } from "../../../components/kit";
import { FollowButton } from "../../../components/FollowButton";
import { ProfileBody } from "../../../components/Profile";
import { ProfileExtras } from "../../../components/ProfileExtras";
import { setWatchList } from "../../../lib/discover";
import { SuggestedAccounts } from "../../../components/SuggestedAccounts";
import { Button, Icon, Screen } from "../../../components/ui";
import { useProfileView } from "../../../lib/analytics";
import { useApi } from "../../../lib/api";
import { useEngagement } from "../../../lib/engagement";
import { openConversation } from "../../../lib/inbox";
import { creatorLabel } from "../../../lib/format";
import { creator, grid, preview } from "../../../lib/preview";
import { color, font, radius } from "../../../lib/theme";
import { compact, useCreatorVideos, useProfile, useVideoList } from "../../../lib/videos";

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
  const blocked = eng.has("block", id ?? "");
  const notified = eng.has("notify", id ?? "");
  const [similar, setSimilar] = useState(false);
  const [menu, setMenu] = useState<"more" | "block" | null>(null);
  const [tab, setTab] = useState("Videos");
  const liked = useVideoList("liked", real ? id : undefined, tab === "Liked");
  const reposts = useVideoList("reposts", real ? id : undefined, tab === "Reposts");
  async function bell() {
    const on = !notified;
    const ok = await eng.toggle("notify", id ?? "", on);
    setNotice(!ok ? "That didn’t work. Try again." : on ? `You’ll hear about @${handle}’s new videos in Activity.` : null);
  }
  async function block(on: boolean) {
    setMenu(null);
    setNotice(null);
    if (!(await eng.toggle("block", id ?? "", on))) setNotice(on ? "They could not be blocked. Try again." : "They could not be unblocked. Try again.");
  }
  const followers = sample ? (creator.followers + (following ? 1 : 0)).toLocaleString("en-US") : profile ? compact(liveFollowers) : "–";
  return (
    <Screen>
      <Header
        title={name}
        right={
          <>
            {following && real ? (
              <IconButton icon={notified ? "notifications-active" : "notifications-none"} label={notified ? "Turn off post notifications" : "Turn on post notifications"} tint={notified ? color.accent : undefined} onPress={() => void bell()} />
            ) : null}
            <IconButton icon="more-horiz" label="More" onPress={() => setMenu("more")} />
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
        photo={profile?.photo_url}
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
          blocked ? (
            <SmallButton label="Unblock" tone="accent" onPress={() => void block(false)} style={{ minWidth: 110 }} />
          ) : (
          <>
            <FollowButton id={id ?? ""} style={{ minWidth: 110 }} />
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
            {real ? <SmallButton label="" a11yLabel={similar ? "Hide suggested accounts" : "Suggested accounts"} icon={similar ? "expand-less" : "expand-more"} onPress={() => setSimilar(!similar)} /> : null}
          </>
          )
        }
        onTab={setTab}
        onPeople={real && !blocked ? (list) => router.push({ pathname: "/people/[id]", params: { id: id!, list } }) : undefined}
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
            <>
              <ProfileExtras userId={id} link={profile?.link} />
              {similar && !blocked ? <SuggestedAccounts id={id!} /> : null}
            </>
          ) : null
        }
        onVideo={(shown, i) => {
          setWatchList(shown, i);
          router.push("/watch");
        }}
        tabs={[
          {
            key: "Videos",
            icon: "grid-view",
            videos: blocked ? [] : videos,
            loading,
            sample: sample ? grid.slice(0, 2) : undefined,
            emptyText: blocked
              ? "You blocked this account. Unblock it to see its videos."
              : profile?.private_account && !following && !videos.length
                ? eng.has("request", id ?? "")
                  ? "This account is private. You asked to follow it."
                  : "This account is private. Follow it to see its videos."
                : "No videos yet",
          },
          { key: "Reposts", icon: "repeat", videos: blocked ? [] : reposts.items, loading: reposts.loading, more: reposts.more, emptyText: "No reposts yet" },
          { key: "Liked", icon: "favorite-border", videos: blocked ? [] : liked.items, loading: liked.loading, more: liked.more, emptyText: "Their liked videos are private, or there are none yet" },
        ]}
      />
      <Sheet visible={menu === "more"} onClose={() => setMenu(null)} title={`@${handle}`} height="auto">
        <View style={styles.sheet}>
          <Group>
            <Row
              icon="flag"
              label="Report account"
              onPress={() => {
                setMenu(null);
                router.push({ pathname: "/report", params: { creator: handle, ...(real ? { creatorId: id } : {}), reason: "Something else" } });
              }}
            />
            <Row icon="block" label={blocked ? "Unblock" : "Block"} tint={blocked ? undefined : color.live} chevron={false} onPress={() => (blocked ? void block(false) : setMenu("block"))} last />
          </Group>
        </View>
      </Sheet>
      <Sheet visible={menu === "block"} onClose={() => setMenu(null)} title={`Block @${handle}?`} height="auto">
        <View style={styles.sheet}>
          <Text style={styles.sheetText}>They can’t follow you, message you, or see and comment on your videos, and you won’t see theirs. They aren’t told. You can unblock them in Settings, under Privacy.</Text>
          <Button label="Block" icon="block" onPress={() => void block(true)} />
          <Button label="Cancel" variant="secondary" onPress={() => setMenu(null)} />
        </View>
      </Sheet>
    </Screen>
  );
}

const styles = StyleSheet.create({
  sheet: { paddingHorizontal: 16, paddingBottom: 8, gap: 12 },
  sheetText: { fontFamily: font.ui, fontSize: 14, lineHeight: 20, color: color.text2 },
  notice: { fontFamily: font.ui, fontSize: 13, color: color.live, textAlign: "center", paddingVertical: 6 },
  link: { flexDirection: "row", alignItems: "center", gap: 6 },
  linkText: { fontFamily: font.uiBold, fontSize: 13, color: color.text },
  playlist: { flexDirection: "row", alignItems: "center", gap: 6, backgroundColor: color.surface3, borderRadius: radius.sm, paddingHorizontal: 12, minHeight: 36 },
  playlistText: { fontFamily: font.uiBold, fontSize: 12, color: color.text },
});
