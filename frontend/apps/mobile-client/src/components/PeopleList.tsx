import type { Schemas } from "@loop/api-client";
import { router } from "expo-router";
import type { ReactNode } from "react";
import { ActivityIndicator, FlatList, Pressable, StyleSheet, Text, View } from "react-native";
import { color, font } from "../lib/theme";
import type { Paged } from "../lib/videos";
import { Empty } from "./kit";
import { Avatar, type IconName } from "./ui";

type User = Schemas["User"];

/** People in rows, each opening their profile, with an action at the end. */
export function PeopleList({ list, action, icon, empty, detail }: { list: Paged<User>; action: (u: User) => ReactNode; icon: IconName; empty: string; detail?: string }) {
  return (
    <FlatList
      data={list.items}
      keyExtractor={(u) => u.id}
      contentContainerStyle={{ padding: 12, gap: 12 }}
      onEndReached={list.more}
      renderItem={({ item: u }) => (
        <View style={styles.row}>
          <Pressable style={[styles.row, { flex: 1 }]} onPress={() => router.push({ pathname: "/u/[id]", params: { id: u.id } })} accessibilityRole="button">
            <Avatar name={u.display_name} src={u.photo_url} size={48} />
            <View style={{ flex: 1 }}>
              <Text style={styles.handle}>@{u.handle}</Text>
              <Text style={styles.meta}>{u.display_name}</Text>
            </View>
          </Pressable>
          {action(u)}
        </View>
      )}
      ListFooterComponent={list.loading ? <ActivityIndicator accessibilityLabel="Loading" color={color.muted} /> : undefined}
      ListEmptyComponent={
        list.loading ? undefined : list.failed ? <Empty icon="cloud-off" title="Couldn’t load this list" detail="Check your connection and try again." /> : <Empty icon={icon} title={empty} detail={detail} />
      }
    />
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: "row", alignItems: "center", gap: 12 },
  handle: { fontFamily: font.uiBold, fontSize: 14, color: color.text },
  meta: { fontFamily: font.ui, fontSize: 12, color: color.muted },
});
