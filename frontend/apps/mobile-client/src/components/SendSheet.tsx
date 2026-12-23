import { useMemo, useState } from "react";
import { ActivityIndicator, FlatList, StyleSheet, Text, TextInput, View } from "react-native";
import { useApi } from "../lib/api";
import { sendVideo, useConversations } from "../lib/inbox";
import { color, font, radius } from "../lib/theme";
import { usePeople, useProfile } from "../lib/videos";
import { Empty, Sheet, SmallButton } from "./kit";
import { Avatar } from "./ui";

/** Sends a video to people you chat with or follow (ADR 0067). */
export function SendSheet({ video, onClose }: { video: { id: string } | null; onClose: () => void }) {
  return (
    <Sheet visible={!!video} onClose={onClose} title="Send to">
      {video ? <Send key={video.id} videoId={video.id} /> : null}
    </Sheet>
  );
}

function Send({ videoId }: { videoId: string }) {
  const { me } = useApi();
  const chats = useConversations();
  const following = usePeople("following", me?.id);
  const [note, setNote] = useState("");
  const ids = useMemo(() => [...new Set([...chats.items.map((c) => c.other_user_id), ...following.items.map((u) => u.id)])], [chats.items, following.items]);
  return (
    <>
      <TextInput style={styles.note} value={note} onChangeText={setNote} maxLength={1000} placeholder="Add a message…" placeholderTextColor={color.muted} accessibilityLabel="Add a message" />
      <FlatList
        data={ids}
        keyExtractor={(id) => id}
        contentContainerStyle={{ padding: 16, gap: 12 }}
        keyboardShouldPersistTaps="handled"
        onEndReached={following.more}
        renderItem={({ item }) => <Person id={item} videoId={videoId} note={note} />}
        ListFooterComponent={chats.loading || following.loading ? <ActivityIndicator accessibilityLabel="Loading" color={color.muted} /> : undefined}
        ListEmptyComponent={chats.loading || following.loading ? undefined : <Empty icon="group" title="Nobody to send it to yet" detail="People you follow or chat with show up here." />}
      />
    </>
  );
}

function Person({ id, videoId, note }: { id: string; videoId: string; note: string }) {
  const { api } = useApi();
  const { profile } = useProfile(id, { fresh: false });
  const [state, setState] = useState<"idle" | "sending" | "sent" | "failed">("idle");
  if (!profile) return null;
  function send() {
    if (state === "sending" || state === "sent") return;
    setState("sending");
    sendVideo(api, id, videoId, note).then(
      () => setState("sent"),
      () => setState("failed"),
    );
  }
  return (
    <View style={styles.row}>
      <Avatar name={profile.display_name} src={profile.photo_url} size={44} />
      <View style={{ flex: 1 }}>
        <Text style={styles.name} numberOfLines={1}>
          {profile.display_name}
        </Text>
        <Text style={styles.handle} accessibilityRole={state === "failed" ? "alert" : undefined}>
          {state === "failed" ? "Not sent. They may not accept messages from you." : `@${profile.handle}`}
        </Text>
      </View>
      <SmallButton
        label={state === "sent" ? "Sent" : state === "sending" ? "Sending…" : "Send"}
        a11yLabel={state === "sent" ? `Sent to @${profile.handle}` : `Send to @${profile.handle}`}
        tone={state === "sent" ? "surface" : "accent"}
        onPress={send}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  note: { marginHorizontal: 16, marginTop: 4, minHeight: 44, borderRadius: radius.md, paddingHorizontal: 12, backgroundColor: color.surface3, color: color.text, fontFamily: font.ui, fontSize: 14 },
  row: { flexDirection: "row", alignItems: "center", gap: 12 },
  name: { fontFamily: font.uiBold, fontSize: 14, color: color.text },
  handle: { fontFamily: font.ui, fontSize: 12, color: color.muted },
});
