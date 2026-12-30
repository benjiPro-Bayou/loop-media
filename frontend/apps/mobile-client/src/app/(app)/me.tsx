import { router } from "expo-router";
import { useState } from "react";
import { Share, View } from "react-native";
import { Header, IconButton, PreviewTag, SmallButton } from "../../components/kit";
import { ProfileBody } from "../../components/Profile";
import { ProfileExtras } from "../../components/ProfileExtras";
import { setWatchList } from "../../lib/discover";
import { TabBar } from "../../components/TabBar";
import { Screen } from "../../components/ui";
import { VideoMenus, type VideoMenu } from "../../components/VideoSheets";
import { useApi } from "../../lib/api";
import { webBase } from "../../lib/links";
import { grid, preview, profileStats } from "../../lib/preview";
import { useServer } from "../../lib/server";
import { compact, useCreatorVideos, useProfile, useVideoList } from "../../lib/videos";

// Screen 16 My profile. Name, handle, bio and link come from /users/me
// (edited in Settings > Edit profile), counts from /users/{id}, playlists
// from /users/{id}/playlists (ADR 0041); the grid shows your videos,
// drafts included, those only you can watch, and the ones you liked (ADR
// 0062). A video that is not playing yet opens its Edit sheet. Test builds show sample counts when the server has none.
export default function Me() {
  const { me } = useApi();
  const { server } = useServer();
  const { videos, loading } = useCreatorVideos(me?.id);
  const { profile } = useProfile(me?.id);
  const [tab, setTab] = useState("Videos");
  const [menu, setMenu] = useState<VideoMenu | null>(null);
  const liked = useVideoList("liked", me?.id, tab === "Liked");
  const reposts = useVideoList("reposts", me?.id, tab === "Reposts");
  const name = me?.display_name ?? "…";
  const handle = me?.handle ?? "";
  return (
    <View style={{ flex: 1 }}>
      <Screen>
        <Header
          title={name}
          left={<IconButton icon="person-add-alt" label="Find friends" onPress={() => router.push("/search")} />}
          right={
            <>
              <IconButton icon="insights" label="Analytics" onPress={() => router.push("/analytics")} />
              <IconButton icon="menu" label="Settings and privacy" onPress={() => router.push("/settings")} />
            </>
          }
        />
        <PreviewTag />
        <ProfileBody
          name={name}
          photo={me?.photo_url}
          handle={handle}
          stats={
            profile
              ? { following: compact(profile.following_count), followers: compact(profile.followers_count), likes: compact(profile.likes_count) }
              : preview
                ? profileStats
                : { following: "–", followers: "–", likes: "–" }
          }
          bio={me?.bio || undefined}
          extra={<ProfileExtras userId={me?.id} link={me?.link} own />}
          onTab={setTab}
          onPeople={me ? (list) => router.push({ pathname: "/people/[id]", params: { id: me.id, list } }) : undefined}
          onVideo={(shown, i) => {
            const v = shown[i]!;
            if (!v.playback) return setMenu({ kind: "edit", video: v });
            const playable = shown.filter((x) => x.playback);
            setWatchList(playable, playable.indexOf(v));
            router.push("/watch");
          }}
          actions={
            <>
              <SmallButton label="Edit profile" onPress={() => router.push("/settings/profile")} />
              <SmallButton label="Share profile" onPress={() => void Share.share({ message: `${webBase(server.origin)}/@${handle}` }).catch(() => undefined)} />
              <SmallButton label="" a11yLabel="Saved" icon="bookmark-border" onPress={() => router.push("/saved")} />
            </>
          }
          tabs={[
            { key: "Videos", icon: "grid-view", videos, loading, sample: preview && videos.length === 0 ? grid : undefined, emptyText: "Your published videos show up here" },
            { key: "Reposts", icon: "repeat", videos: reposts.items, loading: reposts.loading, more: reposts.more, emptyText: "Videos you repost show up here" },
            { key: "Private", icon: "lock-outline", videos: videos.filter((v) => v.audience === "only_me"), loading, emptyText: "Videos only you can watch show up here" },
            {
              key: "Liked",
              icon: "favorite-border",
              videos: liked.items,
              loading: liked.loading,
              more: liked.more,
              emptyText: liked.failed ? "Couldn’t load your liked videos" : "Videos you like show up here",
            },
          ]}
        />
        <VideoMenus menu={menu} onMenu={setMenu} />
        <TabBar />
      </Screen>
    </View>
  );
}
