import { ProblemError, unwrap } from "@loop/api-client";
import * as Crypto from "expo-crypto";
import { router, useLocalSearchParams } from "expo-router";
import { useRef, useState } from "react";
import { StyleSheet, Text, TextInput, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Header, IconButton, Page, SectionLabel, goBack } from "../../components/kit";
import { Button, Notice, Screen } from "../../components/ui";
import { useApi } from "../../lib/api";
import { color, font, radius } from "../../lib/theme";

// Appeal a video removal or an account action (POST /appeals). A
// different moderator from the one who acted reviews it.
const MAX_STATEMENT = 1000;

export default function Appeal() {
  const { api } = useApi();
  const insets = useSafeAreaInsets();
  const p = useLocalSearchParams<{ type: "video" | "account"; id?: string; reason?: string }>();
  const [statement, setStatement] = useState("");
  const [sending, setSending] = useState(false);
  const [failed, setFailed] = useState<string | null>(null);
  const key = useRef(Crypto.randomUUID());
  const type = p.type === "video" ? "video" : "account";
  const ready = statement.trim().length > 0 && (type === "account" || !!p.id);

  async function submit() {
    if (!ready || sending) return;
    setSending(true);
    setFailed(null);
    try {
      unwrap(
        await api.POST("/appeals", {
          params: { header: { "Idempotency-Key": key.current } },
          body: { target_type: type, ...(type === "video" ? { video_id: p.id } : {}), statement: statement.trim() },
        }),
      );
      router.replace("/account-status");
    } catch (e) {
      setFailed(e instanceof ProblemError && e.status < 500 ? (e.problem.detail ?? e.problem.title) : "Check your connection and try again.");
    } finally {
      setSending(false);
    }
  }

  return (
    <Screen>
      <Header title={type === "video" ? "Appeal removal" : "Appeal account action"} right={<IconButton icon="close" label="Close" onPress={() => goBack("/account-status")} />} />
      <Page>
        {p.reason ? <Text style={styles.d}>Reason given: {p.reason}</Text> : null}
        <SectionLabel>Why should we look again?</SectionLabel>
        <View style={[styles.box, { minHeight: 160 }]}>
          <TextInput
            style={[styles.input, { minHeight: 130, textAlignVertical: "top" }]}
            value={statement}
            onChangeText={setStatement}
            maxLength={MAX_STATEMENT}
            multiline
            placeholder="Explain the context we may have missed."
            placeholderTextColor={color.muted}
            accessibilityLabel="Appeal statement"
          />
        </View>
        <Text style={styles.d}>
          {statement.length}/{MAX_STATEMENT}. You can appeal each decision once. A different moderator reviews it and we tell you the outcome in Activity.
        </Text>
        {failed ? <Notice title="Your appeal was not sent" detail={failed} /> : null}
      </Page>
      <View style={{ paddingHorizontal: 16, paddingBottom: Math.max(insets.bottom, 16) }}>
        <Button label={sending ? "Sending…" : "Send appeal"} onPress={() => void submit()} disabled={!ready || sending} />
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  box: { backgroundColor: color.surface, borderRadius: radius.md, paddingHorizontal: 12, paddingVertical: 4, minHeight: 48, justifyContent: "center" },
  input: { fontFamily: font.ui, fontSize: 14, color: color.text, paddingVertical: 10 },
  d: { fontFamily: font.ui, fontSize: 12, color: color.muted, lineHeight: 17 },
});
