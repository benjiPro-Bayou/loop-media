import { router } from "expo-router";
import { Pressable, StyleSheet, Text, View } from "react-native";
import { timeAgo } from "../lib/format";
import type { Conversation } from "../lib/inbox";
import { color, font } from "../lib/theme";
import { useProfile } from "../lib/videos";
import { Avatar } from "./ui";

/** One conversation in the inbox or the message requests. */
export function ConversationRow({ c, mine }: { c: Conversation; mine: boolean }) {
  const { profile } = useProfile(c.other_user_id, { fresh: false });
  const name = profile?.display_name ?? "Loop user";
  const last = c.last_message ? (mine ? `You: ${c.last_message.body}` : c.last_message.body) : "";
  return (
    <Pressable style={styles.row} onPress={() => router.push({ pathname: "/dm/[id]", params: { id: c.id } })} accessibilityRole="button">
      <Avatar name={name} src={profile?.photo_url} size={52} />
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
  row: { flexDirection: "row", alignItems: "center", gap: 12, paddingHorizontal: 14, minHeight: 68 },
  name: { fontFamily: font.uiBold, fontSize: 15, color: color.text },
  sub: { fontFamily: font.ui, fontSize: 13, color: color.muted },
  dot: { width: 10, height: 10, borderRadius: 5, backgroundColor: color.accent },
});
