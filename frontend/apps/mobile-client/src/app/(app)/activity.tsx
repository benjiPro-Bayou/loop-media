import { router, useLocalSearchParams } from "expo-router";
import { useState } from "react";
import { ScrollView, StyleSheet, Text, View } from "react-native";
import { Chip, Empty, Header, IconButton, PreviewTag, SectionLabel, SmallButton, Tile } from "../../components/kit";
import { Avatar, Icon, Screen } from "../../components/ui";
import { useEngagement } from "../../lib/engagement";
import { notifs, preview } from "../../lib/preview";
import { color, font } from "../../lib/theme";

// Screen 14 Activity: notifications filtered by kind. The notifications
// service (S8) feeds it; test builds show sample activity until then.
const FILTERS = ["All", "Likes", "Comments", "Mentions", "Followers"] as const;

export default function Activity() {
  const params = useLocalSearchParams<{ f?: string }>();
  const [f, setF] = useState<string>(FILTERS.includes(params.f as never) ? params.f! : "All");
  const eng = useEngagement();
  const list = (preview ? notifs : []).filter((n) => f === "All" || n.kind === f);
  return (
    <Screen>
      <Header title="Activity" right={<IconButton icon="settings" label="Notification settings" onPress={() => router.push("/settings/notifications")} />} />
      <ScrollView horizontal showsHorizontalScrollIndicator={false} style={{ flexGrow: 0 }} contentContainerStyle={styles.chips}>
        {FILTERS.map((x) => (
          <Chip key={x} label={x} selected={x === f} onPress={() => setF(x)} />
        ))}
      </ScrollView>
      <ScrollView contentContainerStyle={{ paddingHorizontal: 14, paddingBottom: 24 }}>
        {list.length ? (
          <>
            <PreviewTag />
            <SectionLabel>Today</SectionLabel>
            {list.map((n) => {
              const followed = eng.has("follow", n.n);
              return (
                <View key={n.n + n.t} style={styles.row}>
                  <View>
                    <Avatar name={n.n} size={48} />
                    <View style={[styles.kind, { backgroundColor: n.bg }]}>
                      <Icon name={n.i} size={11} tint={color.onAccent} />
                    </View>
                  </View>
                  <Text style={styles.text}>
                    <Text style={styles.name}>{n.n} </Text>
                    {n.t} <Text style={styles.time}>{n.time}</Text>
                  </Text>
                  {n.follow ? (
                    <SmallButton label={followed ? "Friends" : "Follow back"} tone={followed ? "surface" : "accent"} onPress={() => void eng.toggle("follow", n.n)} />
                  ) : (
                    <Tile style={styles.thumb} a11y="Your video" onPress={() => router.push("/me")} />
                  )}
                </View>
              );
            })}
          </>
        ) : (
          <Empty icon="notifications-none" title="No activity yet" detail={preview ? undefined : "Likes, comments, mentions and new followers show up here once notifications are turned on for this server."} />
        )}
      </ScrollView>
    </Screen>
  );
}

const styles = StyleSheet.create({
  chips: { gap: 8, paddingHorizontal: 14, paddingVertical: 8 },
  row: { flexDirection: "row", alignItems: "center", gap: 12, minHeight: 68 },
  kind: { position: "absolute", right: -2, bottom: -2, width: 18, height: 18, borderRadius: 9, alignItems: "center", justifyContent: "center", borderWidth: 2, borderColor: color.bg },
  text: { flex: 1, fontFamily: font.ui, fontSize: 13, lineHeight: 18, color: color.text2 },
  name: { fontFamily: font.uiBold, color: color.text },
  time: { color: color.muted },
  thumb: { width: 40, height: 52, borderRadius: 4 },
});
