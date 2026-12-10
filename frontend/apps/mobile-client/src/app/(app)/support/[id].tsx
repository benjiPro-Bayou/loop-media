import { ProblemError, unwrap } from "@loop/api-client";
import * as Crypto from "expo-crypto";
import { useFocusEffect, useLocalSearchParams } from "expo-router";
import { useCallback, useState } from "react";
import { FlatList, StyleSheet, Text, TextInput, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Empty, Header, IconButton } from "../../../components/kit";
import { Screen } from "../../../components/ui";
import { useApi } from "../../../lib/api";
import { shortDate, STATUS, type TicketDetail } from "../../../lib/support";
import { color, font, radius } from "../../../lib/theme";

// One support request and its conversation (GET /support/tickets/{id}).
// Replying reopens a waiting or solved request.
export default function SupportThread() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const { api } = useApi();
  const insets = useSafeAreaInsets();
  const [t, setT] = useState<TicketDetail | null>(null);
  const [missing, setMissing] = useState(false);
  const [draft, setDraft] = useState("");
  const [sending, setSending] = useState(false);
  const [failed, setFailed] = useState<string | null>(null);

  useFocusEffect(
    useCallback(() => {
      let live = true;
      api
        .GET("/support/tickets/{ticket_id}", { params: { path: { ticket_id: id! } } })
        .then((r) => {
          if (!live) return;
          if (r.response.status === 404 || r.response.status === 400) setMissing(true);
          else setT(unwrap(r));
        })
        .catch(() => undefined);
      return () => {
        live = false;
      };
    }, [api, id]),
  );

  async function send() {
    const body = draft.trim();
    if (!body || sending || !t) return;
    setSending(true);
    setFailed(null);
    try {
      setT(
        unwrap(
          await api.POST("/support/tickets/{ticket_id}/messages", {
            params: { path: { ticket_id: t.id }, header: { "Idempotency-Key": Crypto.randomUUID() } },
            body: { body },
          }),
        ),
      );
      setDraft("");
    } catch (e) {
      setFailed(e instanceof ProblemError && e.status < 500 ? (e.problem.detail ?? e.problem.title) : "Not sent. Check your connection.");
    } finally {
      setSending(false);
    }
  }

  return (
    <Screen>
      <Header title={t ? `Request #${t.number}` : "Request"} />
      {missing ? (
        <View style={{ flex: 1 }}>
          <Empty icon="support-agent" title="Request not found" />
        </View>
      ) : (
        <FlatList
          data={t?.messages ?? []}
          keyExtractor={(m) => m.id}
          contentContainerStyle={{ padding: 14, gap: 8 }}
          ListHeaderComponent={
            t ? (
              <View style={styles.head}>
                <Text style={styles.subject}>{t.subject}</Text>
                <View style={[styles.pill, { backgroundColor: STATUS[t.status].bg }]}>
                  <Text style={[styles.pillText, { color: STATUS[t.status].fg }]}>{STATUS[t.status].label}</Text>
                </View>
              </View>
            ) : undefined
          }
          renderItem={({ item }) => (
            <View style={[styles.bubble, item.from_agent ? styles.theirs : styles.mine]}>
              {item.from_agent ? <Text style={styles.from}>Loop Support</Text> : null}
              <Text style={[styles.text, !item.from_agent && { color: color.onAccent }]}>{item.body}</Text>
              <Text style={[styles.when, !item.from_agent && { color: color.onAccent }]}>{shortDate(item.created_at)}</Text>
            </View>
          )}
          ListFooterComponent={failed ? <Text style={styles.failed}>{failed}</Text> : undefined}
        />
      )}
      {t ? (
        <View style={[styles.composer, { paddingBottom: Math.max(insets.bottom, 10) }]}>
          <View style={styles.inputWrap}>
            <TextInput
              style={styles.input}
              value={draft}
              onChangeText={setDraft}
              placeholder={t.status === "solved" ? "Reply to reopen…" : "Reply…"}
              placeholderTextColor={color.muted}
              accessibilityLabel="Reply"
              maxLength={5000}
              multiline
            />
          </View>
          <IconButton icon="send" label="Send reply" tint={draft.trim() ? color.accent : color.muted} size={20} onPress={() => void send()} />
        </View>
      ) : null}
    </Screen>
  );
}

const styles = StyleSheet.create({
  head: { flexDirection: "row", alignItems: "center", gap: 10, marginBottom: 8 },
  subject: { flex: 1, fontFamily: font.uiBold, fontSize: 16, color: color.text },
  pill: { borderRadius: radius.pill, paddingHorizontal: 8, paddingVertical: 3 },
  pillText: { fontFamily: font.uiBold, fontSize: 10 },
  bubble: { maxWidth: "82%", borderRadius: 18, paddingHorizontal: 14, paddingVertical: 9, gap: 2 },
  mine: { alignSelf: "flex-end", backgroundColor: color.accent },
  theirs: { alignSelf: "flex-start", backgroundColor: color.surface3 },
  from: { fontFamily: font.uiBold, fontSize: 11, color: color.muted },
  text: { fontFamily: font.ui, fontSize: 14, color: color.text },
  when: { fontFamily: font.ui, fontSize: 10, color: color.muted, alignSelf: "flex-end" },
  failed: { fontFamily: font.ui, fontSize: 12, color: color.live, alignSelf: "flex-end" },
  composer: { flexDirection: "row", alignItems: "center", gap: 6, paddingHorizontal: 10, paddingTop: 8, borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: color.line2 },
  inputWrap: { flex: 1, backgroundColor: color.surface3, borderRadius: 21, paddingHorizontal: 14, minHeight: 42, justifyContent: "center" },
  input: { fontFamily: font.ui, color: color.text, fontSize: 14, paddingVertical: 10, maxHeight: 120 },
});
