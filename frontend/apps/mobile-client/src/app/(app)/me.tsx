import { router } from "expo-router";
import { Share, View } from "react-native";
import { Header, IconButton, PreviewTag, SmallButton } from "../../components/kit";
import { ProfileBody } from "../../components/Profile";
import { ProfileExtras } from "../../components/ProfileExtras";
import { setWatchList } from "../../lib/discover";
import { TabBar } from "../../components/TabBar";
import { Screen } from "../../components/ui";
import { useApi } from "../../lib/api";
import { webBase } from "../../lib/links";
import { grid, preview, profileStats } from "../../lib/preview";
import { useServer } from "../../lib/server";
import { compact, useCreatorVideos, useProfile } from "../../lib/videos";

// Screen 16 My profile. Name, handle, bio and link come from /users/me
// (edited in Settings > Edit profile), counts from /users/{id}, playlists
// from /users/{id}/playlists (ADR 0041); the grid shows your videos,
// drafts included. Test builds show sample counts when the server has none.
export default function Me() {
  const { me } = useApi();
  const { server } = useServer();
  const { videos, loading } = useCreatorVideos(me?.id);
  const { profile } = useProfile(me?.id);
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
          onVideo={(i) => {
            const published = videos.filter((v) => v.playback);
            const at = published.indexOf(videos[i]!);
            if (at < 0) return;
            setWatchList(published, at);
            router.push("/watch");
          }}
          actions={
            <>
              <SmallButton label="Edit profile" onPress={() => router.push("/settings/profile")} />
              <SmallButton label="Share profile" onPress={() => void Share.share({ message: `${webBase(server.origin)}/@${handle}` }).catch(() => undefined)} />
              <SmallButton label="" a11yLabel="Saved" icon="bookmark-border" onPress={() => router.push("/settings/content")} />
            </>
          }
          tabs={[
            { key: "Videos", icon: "grid-view" },
            { key: "Reposts", icon: "repeat" },
            { key: "Private", icon: "lock-outline" },
            { key: "Liked", icon: "favorite-border" },
          ]}
          videos={videos}
          sample={preview && videos.length === 0 ? grid : undefined}
          loading={loading}
          emptyText="Your published videos show up here"
        />
        <TabBar />
      </Screen>
    </View>
  );
}
