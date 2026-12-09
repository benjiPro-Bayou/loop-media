import { router, useLocalSearchParams } from "expo-router";
import { useState } from "react";
import { FlatList, Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Empty, Header, IconButton, PreviewTag, Tile } from "../../../components/kit";
import { Avatar, Icon, Screen } from "../../../components/ui";
import { chats, preview, thread, type DmMessage } from "../../../lib/preview";
import { color, font, radius } from "../../../lib/theme";

// Screen 15 Direct message. The messaging service (S8) carries these;
// test builds show a sample conversation and keep sent messages on screen.
export default function Dm() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const insets = useSafeAreaInsets();
  const chat = chats.find((c) => c.id === id);
  const name = chat?.n ?? (id && id !== "new" ? id.charAt(0).toUpperCase() + id.slice(1) : "New message");
  const [msgs, setMsgs] = useState<DmMessage[]>(preview && chat?.id === "theo" ? thread : []);
  const [draft, setDraft] = useState("");
  const send = () => {
    const t = draft.trim();
    if (!t || !preview) return;
    setMsgs((m) => [...m, { id: String(Date.now()), mine: true, text: t }]);
    setDraft("");
  };
  return (
    <Screen>
      <Header
        center={
          <View style={styles.who}>
            <Avatar name={name} size={36} />
            <View>
              <Text style={styles.name} numberOfLines={1}>
                {name}
              </Text>
              {preview && chat ? <Text style={styles.active}>Active now</Text> : null}
            </View>
          </View>
        }
        right={
          <>
            <IconButton icon="outlined-flag" label="Report" onPress={() => router.push({ pathname: "/report", params: { creator: name, reason: "Harassment or bullying" } })} />
            <IconButton icon="more-horiz" label="More" />
          </>
        }
      />
      {preview ? (
        <FlatList
          data={msgs}
          keyExtractor={(m) => m.id}
          contentContainerStyle={{ padding: 14, gap: 8 }}
          ListHeaderComponent={
            <View style={{ alignItems: "center", gap: 6, marginBottom: 8 }}>
              <PreviewTag />
              <Text style={styles.date}>Today 8:12 PM</Text>
            </View>
          }
          ListEmptyComponent={<Empty icon="waving-hand" title={`Say hi to ${name}`} />}
          ListFooterComponent={
            msgs.length && msgs[msgs.length - 1]!.mine ? (
              <Text style={styles.seen}>Seen</Text>
            ) : undefined
          }
          renderItem={({ item }) =>
            item.video ? (
              <Pressable style={styles.card} onPress={() => router.replace("/feed")} accessibilityRole="button">
                <Tile style={styles.cardTile}>
                  <View style={styles.play}>
                    <Icon name="play-arrow" size={36} />
                  </View>
                </Tile>
                <View style={{ padding: 8 }}>
                  <Text style={styles.cardName}>{item.video.u}</Text>
                  <Text style={styles.cardCap} numberOfLines={1}>
                    {item.video.caption}
                  </Text>
                </View>
              </Pressable>
            ) : (
              <View style={[styles.bubble, item.mine ? styles.mine : styles.theirs]}>
                <Text style={[styles.text, item.mine && { color: color.onAccent }]}>{item.text}</Text>
              </View>
            )
          }
        />
      ) : (
        <View style={{ flex: 1 }}>
          <Empty icon="forum" title="Messages aren’t available yet" detail="Direct messages turn on when this server has messaging." />
        </View>
      )}
      <View style={[styles.composer, { paddingBottom: Math.max(insets.bottom, 10) }]}>
        <IconButton icon="photo-camera" label="Camera" tint={color.accent} onPress={() => router.push("/camera")} />
        <View style={styles.inputWrap}>
          <TextInput
            style={styles.input}
            value={draft}
            onChangeText={setDraft}
            placeholder="Message…"
            placeholderTextColor={color.muted}
            accessibilityLabel="Message"
            maxLength={1000}
            onSubmitEditing={send}
            returnKeyType="send"
            editable={preview}
          />
          {draft.trim() ? (
            <IconButton icon="send" label="Send message" tint={color.accent} size={20} onPress={send} />
          ) : (
            <>
              <IconButton icon="mic-none" label="Voice message" size={20} />
              <IconButton icon="sentiment-satisfied-alt" label="Emoji" size={20} />
            </>
          )}
        </View>
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  who: { flexDirection: "row", alignItems: "center", gap: 10, alignSelf: "flex-start" },
  name: { fontFamily: font.uiBold, fontSize: 15, color: color.text, maxWidth: 160 },
  active: { fontFamily: font.ui, fontSize: 11, color: color.accent },
  date: { fontFamily: font.ui, fontSize: 11, color: color.muted },
  bubble: { maxWidth: "78%", borderRadius: 18, paddingHorizontal: 14, paddingVertical: 9 },
  mine: { alignSelf: "flex-end", backgroundColor: color.accent },
  theirs: { alignSelf: "flex-start", backgroundColor: color.surface3 },
  text: { fontFamily: font.ui, fontSize: 14, color: color.text },
  seen: { alignSelf: "flex-end", fontFamily: font.ui, fontSize: 11, color: color.muted, marginTop: 4 },
  card: { width: "48%", minWidth: 160, backgroundColor: color.surface3, borderRadius: radius.md, overflow: "hidden" },
  cardTile: { aspectRatio: 0.85, justifyContent: "center" },
  play: { alignSelf: "center" },
  cardName: { fontFamily: font.uiBold, fontSize: 12, color: color.text },
  cardCap: { fontFamily: font.ui, fontSize: 11, color: color.muted },
  composer: { flexDirection: "row", alignItems: "center", gap: 6, paddingHorizontal: 10, paddingTop: 8, borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: color.line2 },
  inputWrap: { flex: 1, flexDirection: "row", alignItems: "center", backgroundColor: color.surface3, borderRadius: radius.pill, paddingLeft: 14, minHeight: 42 },
  input: { flex: 1, fontFamily: font.ui, color: color.text, fontSize: 14, paddingVertical: 10 },
});
