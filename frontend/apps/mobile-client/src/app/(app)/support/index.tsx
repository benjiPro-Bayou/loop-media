import { unwrap } from "@loop/api-client";
import { router, useFocusEffect } from "expo-router";
import { useCallback, useState } from "react";
import { Pressable, StyleSheet, Text, View } from "react-native";
import { Empty, Header, Page, SmallButton } from "../../../components/kit";
import { Icon, Screen } from "../../../components/ui";
import { useApi } from "../../../lib/api";
import { shortDate, STATUS, type Ticket } from "../../../lib/support";
import { color, font, radius } from "../../../lib/theme";

// Contact support: the caller's requests (GET /support/tickets), newest
// first, and a button to open a new one. Reached from Settings > Support
// and from support replies in Activity.
export default function Support() {
  const { api } = useApi();
  const [list, setList] = useState<Ticket[] | null>(null);
  const [error, setError] = useState(false);
  useFocusEffect(
    useCallback(() => {
      let live = true;
      api
        .GET("/support/tickets", { params: { query: { limit: 50 } } })
        .then((r) => {
          if (!live) return;
          setList(unwrap(r).items);
          setError(false);
        })
        .catch(() => live && setError(true));
      return () => {
        live = false;
      };
    }, [api]),
  );
  return (
    <Screen>
      <Header title="Contact support" />
      <Page>
        <SmallButton label="New request" icon="add" tone="accent" onPress={() => router.push("/support/new")} style={{ alignSelf: "flex-start" }} />
        {error ? <Text style={styles.d}>Couldn’t load your requests. Check your connection.</Text> : null}
        {list && list.length === 0 ? (
          <Empty icon="support-agent" title="No requests yet" detail="Ask us about your account, coins and payouts, or anything else. We reply here and in Activity." />
        ) : null}
        {list?.map((t) => (
          <Pressable
            key={t.id}
            style={styles.card}
            accessibilityRole="button"
            accessibilityLabel={`${t.subject}, ${STATUS[t.status].label}`}
            onPress={() => router.push({ pathname: "/support/[id]", params: { id: t.id } })}
          >
            <Icon name="support-agent" size={22} tint={color.muted} />
            <View style={{ flex: 1, gap: 3 }}>
              <Text style={styles.subject} numberOfLines={1}>
                {t.subject}
              </Text>
              <Text style={styles.d}>
                #{t.number} · updated {shortDate(t.updated_at)}
              </Text>
            </View>
            <View style={[styles.pill, { backgroundColor: STATUS[t.status].bg }]}>
              <Text style={[styles.pillText, { color: STATUS[t.status].fg }]}>{STATUS[t.status].label}</Text>
            </View>
          </Pressable>
        ))}
      </Page>
    </Screen>
  );
}

const styles = StyleSheet.create({
  card: { flexDirection: "row", gap: 12, backgroundColor: color.surface, borderRadius: radius.md, padding: 12, alignItems: "center", minHeight: 56 },
  subject: { fontFamily: font.uiBold, fontSize: 14, color: color.text },
  d: { fontFamily: font.ui, fontSize: 11, color: color.muted },
  pill: { borderRadius: radius.pill, paddingHorizontal: 8, paddingVertical: 3 },
  pillText: { fontFamily: font.uiBold, fontSize: 10 },
});
