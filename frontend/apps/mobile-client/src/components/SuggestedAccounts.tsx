import { router } from "expo-router";
import { ActivityIndicator, Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { color, font, radius } from "../lib/theme";
import { usePeople } from "../lib/videos";
import { FollowButton } from "./FollowButton";
import { Avatar } from "./ui";

/** Accounts that a creator's followers also follow (ADR 0067). */
export function SuggestedAccounts({ id }: { id: string }) {
  const list = usePeople("suggested", id);
  if (list.loading) return <ActivityIndicator accessibilityLabel="Loading" color={color.muted} />;
  if (!list.items.length) return <Text style={styles.none}>{list.failed ? "Couldn’t load suggested accounts." : "No suggested accounts yet."}</Text>;
  return (
    <ScrollView horizontal showsHorizontalScrollIndicator={false} style={{ alignSelf: "stretch" }} contentContainerStyle={{ gap: 8 }} accessibilityLabel="Suggested accounts">
      {list.items.map((u) => (
        <View key={u.id} style={styles.card}>
          <Pressable style={styles.who} onPress={() => router.push({ pathname: "/u/[id]", params: { id: u.id } })} accessibilityRole="button" accessibilityLabel={`Open @${u.handle}’s profile`}>
            <Avatar name={u.display_name} src={u.photo_url} size={56} />
            <Text style={styles.name} numberOfLines={1}>
              {u.display_name}
            </Text>
          </Pressable>
          <FollowButton id={u.id} />
        </View>
      ))}
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  card: { width: 132, alignItems: "center", gap: 10, padding: 12, borderRadius: radius.md, backgroundColor: color.surface },
  who: { alignItems: "center", gap: 6, alignSelf: "stretch" },
  name: { fontFamily: font.uiBold, fontSize: 13, color: color.text },
  none: { fontFamily: font.ui, fontSize: 12, color: color.muted },
});
