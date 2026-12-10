import { ProblemError, unwrap } from "@loop/api-client";
import * as Crypto from "expo-crypto";
import { router } from "expo-router";
import { useRef, useState } from "react";
import { StyleSheet, Text, TextInput, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Chip, Header, IconButton, Page, SectionLabel, goBack } from "../../../components/kit";
import { Button, Notice, Screen } from "../../../components/ui";
import { useApi } from "../../../lib/api";
import { CATEGORIES, type Category } from "../../../lib/support";
import { color, font, radius } from "../../../lib/theme";

// New support request: topic, subject and message (POST /support/tickets).
const MAX_SUBJECT = 120;
const MAX_BODY = 5000;

export default function NewRequest() {
  const { api } = useApi();
  const insets = useSafeAreaInsets();
  const [category, setCategory] = useState<Category | null>(null);
  const [subject, setSubject] = useState("");
  const [body, setBody] = useState("");
  const [sending, setSending] = useState(false);
  const [failed, setFailed] = useState<string | null>(null);
  // One key per request, so a retry after a lost response is not a duplicate.
  const key = useRef(Crypto.randomUUID());
  const ready = category && subject.trim() && body.trim();

  async function submit() {
    if (!ready || sending) return;
    setSending(true);
    setFailed(null);
    try {
      const t = unwrap(
        await api.POST("/support/tickets", {
          params: { header: { "Idempotency-Key": key.current } },
          body: { category, subject: subject.trim(), body: body.trim(), channel: "app" },
        }),
      );
      router.replace({ pathname: "/support/[id]", params: { id: t.id } });
    } catch (e) {
      setFailed(e instanceof ProblemError && e.status < 500 ? (e.problem.detail ?? e.problem.title) : "Check your connection and try again.");
    } finally {
      setSending(false);
    }
  }

  return (
    <Screen>
      <Header title="New request" right={<IconButton icon="close" label="Close" onPress={() => goBack("/support")} />} />
      <Page>
        <SectionLabel>What is it about?</SectionLabel>
        <View style={styles.chips}>
          {CATEGORIES.map((c) => (
            <Chip key={c.id} label={c.label} selected={category === c.id} onPress={() => setCategory(c.id)} />
          ))}
        </View>
        <SectionLabel>Subject</SectionLabel>
        <View style={styles.box}>
          <TextInput
            style={styles.input}
            value={subject}
            onChangeText={setSubject}
            maxLength={MAX_SUBJECT}
            placeholder="A few words, like “Payout not received”"
            placeholderTextColor={color.muted}
            accessibilityLabel="Subject"
          />
        </View>
        <SectionLabel>Message</SectionLabel>
        <View style={[styles.box, { minHeight: 140 }]}>
          <TextInput
            style={[styles.input, { minHeight: 110, textAlignVertical: "top" }]}
            value={body}
            onChangeText={setBody}
            maxLength={MAX_BODY}
            multiline
            placeholder="Tell us what happened and when."
            placeholderTextColor={color.muted}
            accessibilityLabel="Message"
          />
        </View>
        <Text style={styles.d}>Never share your password or one-time codes. Loop Support will never ask for them.</Text>
        {failed ? <Notice title="Your request was not sent" detail={failed} /> : null}
      </Page>
      <View style={{ paddingHorizontal: 16, paddingBottom: Math.max(insets.bottom, 16) }}>
        <Button label={sending ? "Sending…" : "Send"} onPress={() => void submit()} disabled={!ready || sending} />
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  chips: { flexDirection: "row", flexWrap: "wrap", gap: 8 },
  box: { backgroundColor: color.surface, borderRadius: radius.md, paddingHorizontal: 12, paddingVertical: 4, minHeight: 48, justifyContent: "center" },
  input: { fontFamily: font.ui, fontSize: 14, color: color.text, paddingVertical: 10 },
  d: { fontFamily: font.ui, fontSize: 11, color: color.muted },
});
