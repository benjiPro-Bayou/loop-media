import { router, useLocalSearchParams } from "expo-router";
import { useState } from "react";
import { FlatList, Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Empty, Header, IconButton, PreviewTag, SmallButton, Tile } from "../../../components/kit";
import { SharedVideo } from "../../../components/SharedVideo";
import { Avatar, Icon, Screen } from "../../../components/ui";
import { useApi } from "../../../lib/api";
import { SHARED_VIDEO, useThread } from "../../../lib/inbox";
import { chats, preview, thread, type DmMessage } from "../../../lib/preview";
import { color, font, radius } from "../../../lib/theme";
import { useProfile } from "../../../lib/videos";

// Screen 15 Direct message. A conversation ID loads from /conversations
// (polled every few seconds); preview test builds show the design's sample
// conversation for sample IDs and keep sent messages on screen.
const UUID = /^[0-9a-f-]{36}$/i;

export default function Dm() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const real = UUID.test(id ?? "");
  const sample = !real && preview;
  const insets = useSafeAreaInsets();
  const { me } = useApi();
  const live = useThread(real ? id : undefined);
  const { profile } = useProfile(live.conversation?.other_user_id, { fresh: false });
  const chat = chats.find((c) => c.id === id);
  const name = real
    ? (profile?.display_name ?? "Conversation")
    : (chat?.n ?? (id && id !== "new" ? id.charAt(0).toUpperCase() + id.slice(1) : "New message"));
  const [msgs, setMsgs] = useState<DmMessage[]>(sample && chat?.id === "theo" ? thread : []);
  const [draft, setDraft] = useState("");
  const [sending, setSending] = useState(false);
  const shown: (DmMessage & { videoId?: string })[] = real ? live.messages.map((m) => ({ id: m.id, mine: m.sender_id === me?.id, text: m.body, videoId: m.video_id })) : msgs;
  const send = async () => {
    const t = draft.trim();
    if (!t || sending) return;
    if (real) {
      setSending(true);
      const ok = await live.send(t);
      setSending(false);
      if (ok) setDraft("");
      return;
    }
    if (!sample) return;
    setMsgs((m) => [...m, { id: String(Date.now()), mine: true, text: t }]);
    setDraft("");
  };
  const canType = real ? !live.error : sample;
  const [accepting, setAccepting] = useState(false);
  const request = real && !live.error && live.conversation?.request;
  return (
    <Screen>
      <Header
        center={
          <Pressable
            style={styles.who}
            disabled={!live.conversation}
            onPress={() => router.push({ pathname: "/u/[id]", params: { id: live.conversation!.other_user_id } })}
            accessibilityRole={live.conversation ? "button" : undefined}
            accessibilityLabel={live.conversation ? `Open ${name}’s profile` : undefined}
          >
            <Avatar name={name} size={36} />
            <View>
              <Text style={styles.name} numberOfLines={1}>
                {name}
              </Text>
              {sample && chat ? <Text style={styles.active}>Active now</Text> : null}
            </View>
          </Pressable>
        }
        right={
          <>
            <IconButton
              icon="outlined-flag"
              label="Report"
              onPress={() =>
                router.push({
                  pathname: "/report",
                  params: { creator: name, ...(live.conversation ? { creatorId: live.conversation.other_user_id } : {}), reason: "Harassment or bullying" },
                })
              }
            />
          </>
        }
      />
      {real && live.error ? (
        <View style={{ flex: 1 }}>
          <Empty
            icon={live.error === "blocked" ? "block" : "forum"}
            title={live.error === "blocked" ? "You can’t message this account" : "Conversation not found"}
            detail={live.error === "blocked" ? "One of you has blocked the other." : undefined}
          />
        </View>
      ) : real || sample ? (
        <FlatList
          data={shown}
          keyExtractor={(m) => m.id}
          contentContainerStyle={{ padding: 14, gap: 8 }}
          ListHeaderComponent={
            sample ? (
              <View style={{ alignItems: "center", gap: 6, marginBottom: 8 }}>
                <PreviewTag />
                <Text style={styles.date}>Today 8:12 PM</Text>
              </View>
            ) : undefined
          }
          ListEmptyComponent={<Empty icon="waving-hand" title={`Say hi to ${name}`} />}
          ListFooterComponent={
            sample && msgs.length && msgs[msgs.length - 1]!.mine ? (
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
            ) : item.videoId ? (
              <View style={{ gap: 4 }}>
                <SharedVideo id={item.videoId} mine={item.mine} />
                {item.text !== SHARED_VIDEO ? <Bubble mine={item.mine} text={item.text ?? ""} /> : null}
              </View>
            ) : (
              <Bubble mine={item.mine} text={item.text ?? ""} />
            )
          }
        />
      ) : (
        <View style={{ flex: 1 }}>
          <Empty icon="forum" title="Start a conversation" detail="Find someone, open their profile and tap Message.">
            <SmallButton label="Find people" tone="accent" onPress={() => router.replace("/search")} />
          </Empty>
        </View>
      )}
      {request ? (
        <View style={styles.request}>
          <Text style={styles.requestText}>
            {name} wants to message you. Accept to move this to your inbox; replying accepts too.
          </Text>
          <SmallButton
            label={accepting ? "Accepting…" : "Accept"}
            tone="accent"
            onPress={async () => {
              setAccepting(true);
              await live.accept();
              setAccepting(false);
            }}
          />
        </View>
      ) : null}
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
            onSubmitEditing={() => void send()}
            returnKeyType="send"
            editable={canType}
          />
          {draft.trim() ? (
            <IconButton icon="send" label="Send message" tint={color.accent} size={20} onPress={() => void send()} />
          ) : null}
        </View>
      </View>
    </Screen>
  );
}

function Bubble({ mine, text }: { mine: boolean; text: string }) {
  return (
    <View style={[styles.bubble, mine ? styles.mine : styles.theirs]}>
      <Text style={[styles.text, mine && { color: color.onAccent }]}>{text}</Text>
    </View>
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
  request: { gap: 10, padding: 14, borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: color.line2, alignItems: "flex-start" },
  requestText: { fontFamily: font.ui, fontSize: 13, color: color.text2 },
  composer: { flexDirection: "row", alignItems: "center", gap: 6, paddingHorizontal: 10, paddingTop: 8, borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: color.line2 },
  inputWrap: { flex: 1, flexDirection: "row", alignItems: "center", backgroundColor: color.surface3, borderRadius: radius.pill, paddingLeft: 14, minHeight: 42 },
  input: { flex: 1, fontFamily: font.ui, color: color.text, fontSize: 14, paddingVertical: 10 },
});
