import { router } from "expo-router";
import { ActivityIndicator, FlatList } from "react-native";
import { Empty, Header, Tile } from "../../components/kit";
import { Screen } from "../../components/ui";
import { useApi } from "../../lib/api";
import { setWatchList } from "../../lib/discover";
import { color } from "../../lib/theme";
import { useVideoList } from "../../lib/videos";

// Videos the caller saved, latest first (ADR 0062). Only they see it.
export default function Saved() {
  const { me } = useApi();
  const list = useVideoList("saved", me?.id);
  return (
    <Screen>
      <Header title="Saved" />
      <FlatList
        data={list.items}
        keyExtractor={(v) => v.id}
        numColumns={3}
        columnWrapperStyle={{ gap: "0.5%" as unknown as number }}
        contentContainerStyle={{ gap: 2, paddingBottom: 24 }}
        onEndReached={list.more}
        renderItem={({ item, index }) => (
          <Tile
            style={{ width: "33%", aspectRatio: 0.75 }}
            cover={item.playback?.thumbnail_url}
            a11y={item.caption || "Video"}
            onPress={() => {
              setWatchList(list.items, index);
              router.push("/watch");
            }}
          />
        )}
        ListFooterComponent={list.loading ? <ActivityIndicator accessibilityLabel="Loading" color={color.muted} style={{ marginTop: 24 }} /> : undefined}
        ListEmptyComponent={
          list.loading ? undefined : (
            <Empty
              icon={list.failed ? "cloud-off" : "bookmark-border"}
              title={list.failed ? "Couldn’t load your saved videos" : "Nothing saved yet"}
              detail={list.failed ? "Check your connection and try again." : "Tap the bookmark on a video to keep it here. Only you can see this list."}
            />
          )
        }
      />
    </Screen>
  );
}
