import { router } from "expo-router";
import { useState } from "react";
import { Linking, Pressable, ScrollView, StyleSheet, Text, TextInput, View } from "react-native";
import { useApi } from "../lib/api";
import { playlists, usePlaylists } from "../lib/discover";
import { color, font, radius } from "../lib/theme";
import { Sheet } from "./kit";
import { Button, Icon, Notice } from "./ui";

// Under the profile header (screens 16 and 17): the creator's link and
// playlists (ADR 0041). The owner also gets "New playlist".
export function ProfileExtras({ userId, link, own }: { userId: string | undefined; link?: string | null; own?: boolean }) {
  const lists = usePlaylists(userId);
  const [creating, setCreating] = useState(false);
  const shown = lists.data.filter((p) => own || p.video_count > 0);
  if (!link && !shown.length && !own) return null;
  return (
    <>
      {link ? (
        <Pressable style={styles.link} onPress={() => void Linking.openURL(link)} accessibilityRole="link" hitSlop={6}>
          <Icon name="link" size={16} />
          <Text style={styles.linkText} numberOfLines={1}>
            {link.replace(/^https:\/\//, "").replace(/\/$/, "")}
          </Text>
        </Pressable>
      ) : null}
      {shown.length || own ? (
        <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={{ gap: 6 }}>
          {shown.map((p) => (
            <Pressable key={p.id} style={styles.playlist} accessibilityRole="button" accessibilityLabel={`Playlist ${p.name}, ${p.video_count} videos`} onPress={() => router.push({ pathname: "/playlist/[id]", params: { id: p.id } })}>
              <Icon name="playlist-play" size={18} />
              <Text style={styles.playlistText}>
                {p.name} ({p.video_count})
              </Text>
            </Pressable>
          ))}
          {own ? (
            <Pressable style={styles.playlist} accessibilityRole="button" onPress={() => setCreating(true)}>
              <Icon name="playlist-add" size={18} />
              <Text style={styles.playlistText}>New playlist</Text>
            </Pressable>
          ) : null}
        </ScrollView>
      ) : null}
      {own ? <NamePlaylist visible={creating} onClose={() => setCreating(false)} onDone={(id) => { setCreating(false); lists.reload(); router.push({ pathname: "/playlist/[id]", params: { id } }); }} /> : null}
    </>
  );
}

/** Sheet asking for a playlist name; creates it, or renames `id`. */
export function NamePlaylist({ visible, onClose, onDone, id, initial = "" }: { visible: boolean; onClose: () => void; onDone: (id: string) => void; id?: string; initial?: string }) {
  const { api } = useApi();
  const [name, setName] = useState(initial);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const save = async () => {
    setBusy(true);
    setError(null);
    try {
      const p = id ? await playlists.rename(api, id, name.trim()) : await playlists.create(api, name.trim());
      setName("");
      onDone(p.id);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <Sheet visible={visible} onClose={onClose} title={id ? "Rename playlist" : "New playlist"} height="auto">
      <View style={{ padding: 16, gap: 12 }}>
        <View style={styles.field}>
          <TextInput
            style={styles.input}
            value={name}
            onChangeText={setName}
            maxLength={40}
            autoFocus
            placeholder="Name, like “Weeknight dinners”"
            placeholderTextColor={color.muted}
            accessibilityLabel="Playlist name"
            onSubmitEditing={() => name.trim() && void save()}
          />
        </View>
        {error ? <Notice title="Couldn’t save the playlist" detail={error} /> : null}
        <Button label={id ? "Save" : "Create"} onPress={() => void save()} disabled={!name.trim()} busy={busy} />
      </View>
    </Sheet>
  );
}

const styles = StyleSheet.create({
  link: { flexDirection: "row", alignItems: "center", gap: 6, maxWidth: "90%", minHeight: 28 },
  linkText: { fontFamily: font.uiBold, fontSize: 13, color: color.text },
  playlist: { flexDirection: "row", alignItems: "center", gap: 6, backgroundColor: color.surface3, borderRadius: radius.sm, paddingHorizontal: 12, minHeight: 36 },
  playlistText: { fontFamily: font.uiBold, fontSize: 12, color: color.text },
  field: { backgroundColor: color.surface3, borderRadius: radius.md, paddingHorizontal: 12 },
  input: { fontFamily: font.ui, fontSize: 15, color: color.text, paddingVertical: 12 },
});
