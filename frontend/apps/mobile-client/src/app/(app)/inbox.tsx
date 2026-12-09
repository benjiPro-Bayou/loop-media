import { router } from "expo-router";
import { Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Empty, Header, IconButton, PreviewTag, SectionLabel } from "../../components/kit";
import { TabBar } from "../../components/TabBar";
import { Avatar, Icon, Screen } from "../../components/ui";
import { useApi } from "../../lib/api";
import { timeAgo } from "../../lib/format";
import { useConversations, useUnreadCount, type Conversation } from "../../lib/inbox";
import { activitySummary, chats, friends, preview } from "../../lib/preview";
import { color, font, radius } from "../../lib/theme";
import { useProfile } from "../../lib/videos";

// Screen 13 Inbox: notes, activity and direct messages. Activity and
// conversations come from /notifications and /conversations (polled);
// preview test builds show the design's sample conversations instead.
export default function Inbox() {
  const { me } = useApi();
  const insets = useSafeAreaInsets();
  const unread = useUnreadCount();
  const conversations = useConversations();
  return (
    <Screen>
      <Header
        title="Inbox"
        left={<IconButton icon="person-add-alt" label="Find friends" onPress={() => router.push("/search")} />}
        right={<IconButton icon="edit-square" label="New message" onPress={() => router.push({ pathname: "/dm/[id]", params: { id: "new" } })} />}
      />
      <ScrollView contentContainerStyle={{ paddingBottom: insets.bottom + 12 }}>
        <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.notes}>
          <View style={styles.note}>
            <View style={[styles.ring, { borderStyle: "dashed", borderColor: color.line2 }]}>
              <Icon name="add" size={28} tint={color.text2} />
            </View>
            <Text style={styles.noteText}>Your note</Text>
          </View>
          {preview
            ? friends.map((f) => (
                <Pressable key={f} style={styles.note} onPress={() => router.push({ pathname: "/dm/[id]", params: { id: f.toLowerCase() } })} accessibilityRole="button">
                  <View style={[styles.ring, { borderColor: color.accent }]}>
                    <Avatar name={f} size={54} />
                  </View>
                  <Text style={styles.noteText}>{f}</Text>
                </Pressable>
              ))
            : null}
        </ScrollView>
        {preview ? (
          <>
            <View style={{ paddingHorizontal: 14 }}>
              <PreviewTag />
            </View>
            {activitySummary.map((a) => (
              <Pressable key={a.n} style={styles.row} onPress={() => router.push(a.to as never)} accessibilityRole="button">
                <View style={[styles.circle, { backgroundColor: a.bg }]}>
                  <Icon name={a.i} tint={color.onAccent} />
                </View>
                <View style={{ flex: 1 }}>
                  <Text style={styles.name}>{a.n}</Text>
                  <Text style={styles.sub} numberOfLines={1}>
                    {a.s}
                  </Text>
                </View>
                <View style={styles.badge}>
                  <Text style={styles.badgeText}>{a.c}</Text>
                </View>
              </Pressable>
            ))}
            <View style={{ paddingHorizontal: 14 }}>
              <SectionLabel>Messages</SectionLabel>
            </View>
            {chats.map((c) => (
              <Pressable key={c.id} style={styles.row} onPress={() => router.push({ pathname: "/dm/[id]", params: { id: c.id } })} accessibilityRole="button">
                <Avatar name={c.n} size={52} />
                <View style={{ flex: 1 }}>
                  <Text style={styles.name}>{c.n}</Text>
                  <Text style={[styles.sub, { color: c.unread ? color.text : color.muted }]} numberOfLines={1}>
                    {c.m}
                  </Text>
                </View>
                <View style={{ alignItems: "flex-end", gap: 6 }}>
                  <Text style={styles.sub}>{c.t}</Text>
                  {c.unread ? <View style={styles.dot} accessibilityRole="image" accessibilityLabel="Unread" /> : null}
                </View>
              </Pressable>
            ))}
          </>
        ) : (
          <>
            <Pressable style={styles.row} onPress={() => router.push("/activity")} accessibilityRole="button">
              <View style={[styles.circle, { backgroundColor: color.live }]}>
                <Icon name="notifications" tint={color.onAccent} />
              </View>
              <View style={{ flex: 1 }}>
                <Text style={styles.name}>Activity</Text>
                <Text style={styles.sub}>Likes, comments and new followers</Text>
              </View>
              {unread ? (
                <View style={styles.badge}>
                  <Text style={styles.badgeText} accessibilityLabel={`${unread} new`}>
                    {unread > 99 ? "99+" : unread}
                  </Text>
                </View>
              ) : (
                <Icon name="chevron-right" tint={color.muted2} />
              )}
            </Pressable>
            <View style={{ paddingHorizontal: 14 }}>
              <SectionLabel>Messages</SectionLabel>
            </View>
            {conversations.items.length ? (
              conversations.items.map((c) => <ConversationRow key={c.id} c={c} mine={c.last_message?.sender_id === me?.id} />)
            ) : conversations.loading ? null : (
              <Empty icon="chat-bubble-outline" title={`No messages yet${me ? `, ${me.display_name}` : ""}`} detail="Open someone’s profile and tap Message to start a conversation." />
            )}
          </>
        )}
      </ScrollView>
      <TabBar />
    </Screen>
  );
}

function ConversationRow({ c, mine }: { c: Conversation; mine: boolean }) {
  const { profile } = useProfile(c.other_user_id, { fresh: false });
  const name = profile?.display_name ?? "Loop user";
  const last = c.last_message ? (mine ? `You: ${c.last_message.body}` : c.last_message.body) : "";
  return (
    <Pressable
      style={styles.row}
      onPress={() => router.push({ pathname: "/dm/[id]", params: { id: c.id } })}
      accessibilityRole="button"
    >
      <Avatar name={name} size={52} />
      <View style={{ flex: 1 }}>
        <Text style={styles.name} numberOfLines={1}>
          {name}
        </Text>
        <Text style={[styles.sub, { color: c.unread ? color.text : color.muted }]} numberOfLines={1}>
          {last}
        </Text>
      </View>
      <View style={{ alignItems: "flex-end", gap: 6 }}>
        <Text style={styles.sub}>{timeAgo(c.updated_at)}</Text>
        {c.unread ? <View style={styles.dot} accessibilityRole="image" accessibilityLabel="Unread" /> : null}
      </View>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  notes: { gap: 16, paddingHorizontal: 14, paddingVertical: 10 },
  note: { alignItems: "center", gap: 6, width: 66 },
  ring: { width: 62, height: 62, borderRadius: 31, borderWidth: 2, alignItems: "center", justifyContent: "center" },
  noteText: { fontFamily: font.ui, fontSize: 11, color: color.muted },
  row: { flexDirection: "row", alignItems: "center", gap: 12, paddingHorizontal: 14, minHeight: 68 },
  circle: { width: 52, height: 52, borderRadius: 26, alignItems: "center", justifyContent: "center" },
  name: { fontFamily: font.uiBold, fontSize: 15, color: color.text },
  sub: { fontFamily: font.ui, fontSize: 13, color: color.muted },
  badge: { backgroundColor: color.live, borderRadius: radius.pill, minWidth: 24, paddingHorizontal: 8, paddingVertical: 2, alignItems: "center" },
  badgeText: { fontFamily: font.uiBold, fontSize: 12, color: color.onAccent },
  dot: { width: 10, height: 10, borderRadius: 5, backgroundColor: color.accent },
});
