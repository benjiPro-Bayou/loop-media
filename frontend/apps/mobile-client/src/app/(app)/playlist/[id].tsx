import { unwrap, type Video } from "@loop/api-client";
import { router, useLocalSearchParams } from "expo-router";
import { useState } from "react";
import { ActivityIndicator, Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { Empty, Header, IconButton, Sheet, Tile } from "../../../components/kit";
import { NamePlaylist } from "../../../components/ProfileExtras";
import { Button, Icon, Notice, Screen } from "../../../components/ui";
import { useApi } from "../../../lib/api";
import { playlists, setWatchList, useLoad, usePlaylistVideos, type Playlist } from "../../../lib/discover";
import { color, font, radius } from "../../../lib/theme";
import { useCreatorVideos } from "../../../lib/videos";

// A playlist (ADR 0041): its videos, most recently added first. The owner
// adds their own published videos, takes them out, renames or deletes it.
export default function PlaylistPage() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const { api, me } = useApi();
  const videos = usePlaylistVideos(id);
  const info = useLoad<Playlist | null>(id ? () => api.GET("/playlists/{playlist_id}", { params: { path: { playlist_id: id } } }).then(unwrap) : null, null, [api, id]);
  const own = !!info.data && info.data.owner_id === me?.id;
  const [adding, setAdding] = useState(false);
  const [renaming, setRenaming] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const act = (f: () => Promise<unknown>) =>
    f()
      .then(() => {
        videos.reload();
        info.reload();
      })
      .catch((e: Error) => setError(e.message));
  return (
    <Screen>
      <Header
        title={info.data?.name ?? "Playlist"}
        right={
          own ? (
            <>
              <IconButton icon="edit" label="Rename playlist" onPress={() => setRenaming(true)} />
              <IconButton icon="delete-outline" label="Delete playlist" onPress={() => void playlists.remove(api, id!).then(() => router.back()).catch((e: Error) => setError(e.message))} />
            </>
          ) : null
        }
      />
      {error ? <Notice title="Something went wrong" detail={error} /> : null}
      {videos.loading && !videos.data.length ? (
        <ActivityIndicator accessibilityLabel="Loading" color={color.muted} style={{ marginTop: 24 }} />
      ) : (
        <ScrollView contentContainerStyle={{ paddingBottom: 24 }}>
          {own ? (
            <View style={{ padding: 14 }}>
              <Button label="Add videos" icon="playlist-add" variant="secondary" onPress={() => setAdding(true)} />
            </View>
          ) : null}
          <View style={styles.grid}>
            {videos.data.map((v, i) => (
              <Tile
                key={v.id}
                style={styles.cell}
                cover={v.playback?.thumbnail_url}
                a11y={v.caption || "Video"}
                onPress={() => {
                  setWatchList(videos.data, i);
                  router.push("/watch");
                }}
              >
                {own ? (
                  <IconButton icon="remove-circle" label="Take out of the playlist" size={22} style={styles.remove} onPress={() => void act(() => playlists.take(api, id!, v.id))} />
                ) : null}
              </Tile>
            ))}
          </View>
          {!videos.data.length ? <Empty icon="playlist-play" title="No videos in this playlist" detail={own ? "Add your published videos to it." : undefined} /> : null}
        </ScrollView>
      )}
      {own && me ? <AddVideos visible={adding} onClose={() => setAdding(false)} creator={me.id} inList={videos.data} onAdd={(v) => act(() => playlists.add(api, id!, v))} /> : null}
      {own ? <NamePlaylist visible={renaming} id={id} initial={info.data?.name} onClose={() => setRenaming(false)} onDone={() => { setRenaming(false); info.reload(); }} /> : null}
    </Screen>
  );
}

function AddVideos({ visible, onClose, creator, inList, onAdd }: { visible: boolean; onClose: () => void; creator: string; inList: Video[]; onAdd: (id: string) => Promise<unknown> }) {
  const { videos } = useCreatorVideos(visible ? creator : undefined);
  const published = videos.filter((v) => v.state === "published" && !inList.some((x) => x.id === v.id));
  return (
    <Sheet visible={visible} onClose={onClose} title="Add videos" height="70%">
      <ScrollView contentContainerStyle={styles.grid}>
        {published.map((v) => (
          <Pressable key={v.id} style={styles.cell} onPress={() => void onAdd(v.id)} accessibilityRole="button" accessibilityLabel={`Add ${v.caption || "video"}`}>
            <Tile style={StyleSheet.absoluteFill} cover={v.playback?.thumbnail_url} a11y={v.caption || "Video"} />
            <View style={styles.add}>
              <Icon name="add" size={18} tint={color.onAccent} />
            </View>
          </Pressable>
        ))}
      </ScrollView>
      {!published.length ? <Text style={styles.none}>All your published videos are in this playlist.</Text> : null}
    </Sheet>
  );
}

const styles = StyleSheet.create({
  grid: { flexDirection: "row", flexWrap: "wrap", columnGap: "0.5%", rowGap: 2 },
  cell: { width: "33%", aspectRatio: 0.75, borderRadius: radius.sm, overflow: "hidden" },
  remove: { position: "absolute", top: 2, right: 2 },
  add: { position: "absolute", bottom: 6, right: 6, width: 28, height: 28, borderRadius: 14, backgroundColor: color.accent, alignItems: "center", justifyContent: "center" },
  none: { fontFamily: font.ui, fontSize: 13, color: color.muted, textAlign: "center", padding: 16 },
});
