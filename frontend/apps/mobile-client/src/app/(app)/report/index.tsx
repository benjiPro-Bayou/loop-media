import { ProblemError, unwrap } from "@loop/api-client";
import * as Crypto from "expo-crypto";
import { router, useLocalSearchParams } from "expo-router";
import { useState } from "react";
import { Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Group, Header, IconButton, Page, Row, SectionLabel, goBack } from "../../../components/kit";
import { Button, Notice, Screen } from "../../../components/ui";
import { useApi } from "../../../lib/api";
import { seed, seedFollow, toggle } from "../../../lib/engagement";
import { usePref } from "../../../lib/prefs";
import { preview, reportSubs, type MyReport } from "../../../lib/preview";
import { color, font, radius } from "../../../lib/theme";

// Screen R3 Report details. Reports go to POST /reports: a comment, else
// the video when one is open, otherwise the user. Sample content in test builds (ids that are
// not UUIDs) is kept in "My reports" on this device instead, labelled
// Preview. Anything else that cannot be reported says so.
const MAX = 300;
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export default function ReportDetails() {
  const p = useLocalSearchParams<{ video?: string; comment?: string; creator?: string; creatorId?: string; reason?: string }>();
  const { api } = useApi();
  const insets = useSafeAreaInsets();
  const reason = p.reason && reportSubs[p.reason] ? p.reason : "Something else";
  const subs = reportSubs[reason]!;
  const [sub, setSub] = useState(0);
  const [details, setDetails] = useState("");
  const [block, setBlock] = useState(false);
  const [mine, setMine] = usePref<MyReport[]>("reports.mine", []);
  const [failed, setFailed] = useState<string | null>(null);
  const [sending, setSending] = useState(false);
  const who = p.creator ?? "this account";
  const target = p.comment && UUID.test(p.comment) ? { type: "comment" as const, id: p.comment } : p.video && UUID.test(p.video) ? { type: "video" as const, id: p.video } : p.creatorId && UUID.test(p.creatorId) ? { type: "user" as const, id: p.creatorId } : null;
  const done = () => router.replace({ pathname: "/report/done", params: { creator: who, ...(p.comment ? { comment: p.comment } : {}), ...(p.creatorId ? { creatorId: p.creatorId } : {}) } });

  async function submit() {
    setFailed(null);
    if (!target) {
      if (!preview) return setFailed("This can’t be reported from here yet.");
      if (block && p.creator) void toggle("block", p.creator, true);
      if (p.video) void toggle("hide", p.video, true);
      const now = new Date();
      setMine([{ u: who, reason, d: `Submitted today, ${now.toLocaleTimeString([], { hour: "numeric", minute: "2-digit" })}`, status: "In review" }, ...mine]);
      return done();
    }
    setSending(true);
    try {
      unwrap(
        await api.POST("/reports", {
          params: { header: { "Idempotency-Key": Crypto.randomUUID() } },
          body: {
            target_type: target.type,
            target_id: target.id,
            reason,
            sub_reason: subs[sub],
            ...(details.trim() ? { details: details.trim() } : {}),
            at_ms: target.type === "video" ? 0 : null,
            block,
          },
        }),
      );
      // The server has blocked them; mirror it so their videos leave the feed.
      if (block && p.creatorId) {
        seed("block", p.creatorId, true);
        seedFollow(p.creatorId, { viewer_follows: false });
      }
      if (p.video) void toggle("hide", p.video, true);
      done();
    } catch (e) {
      setFailed(e instanceof ProblemError && e.status < 500 ? (e.problem.detail ?? e.problem.title) : "Check your connection and try again.");
    } finally {
      setSending(false);
    }
  }

  return (
    <Screen>
      <Header title={reason} right={<IconButton icon="close" label="Close" onPress={() => goBack()} />} />
      <Page>
        <SectionLabel>What best describes it?</SectionLabel>
        <Group>
          {subs.map((s, k) => (
            <Pressable key={s} onPress={() => setSub(k)} accessibilityRole="radio" aria-checked={k === sub} style={[styles.radioRow, k < subs.length - 1 && styles.line]}>
              <Text style={styles.radioText}>{s}</Text>
              <View style={[styles.radio, { borderWidth: k === sub ? 7 : 2, borderColor: k === sub ? color.accent : "#4a4844" }]} />
            </Pressable>
          ))}
        </Group>
        <SectionLabel>Add details (optional)</SectionLabel>
        <View style={styles.area}>
          <TextInput
            style={styles.input}
            value={details}
            onChangeText={setDetails}
            maxLength={MAX}
            multiline
            placeholder="Tell us more so our team can review faster…"
            placeholderTextColor={color.muted}
            accessibilityLabel="Details"
          />
          <Text style={styles.count}>
            {details.length}/{MAX}
          </Text>
        </View>
        <Group>
          {p.video ? <Row icon="timer" label="Problem starts at" sub="Helps reviewers find it" value="0:00" /> : null}
          <Row icon="block" label={`Also block ${who}`} toggle={{ value: block, onChange: setBlock }} last />
        </Group>
        {failed ? <Notice title="Your report was not sent" detail={`${failed} If someone is in danger, contact local emergency services.`} /> : null}
      </Page>
      <View style={{ paddingHorizontal: 16, paddingBottom: Math.max(insets.bottom, 16) }}>
        <Button label={sending ? "Sending…" : "Submit report"} onPress={() => void submit()} disabled={sending} style={{ backgroundColor: color.live }} />
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  radioRow: { flexDirection: "row", alignItems: "center", paddingHorizontal: 14, minHeight: 50, gap: 12 },
  line: { borderBottomWidth: StyleSheet.hairlineWidth, borderBottomColor: color.line2 },
  radioText: { flex: 1, fontFamily: font.uiMedium, fontSize: 14, color: color.text },
  radio: { width: 20, height: 20, borderRadius: 10 },
  area: { backgroundColor: color.surface, borderRadius: radius.md, padding: 12, minHeight: 110 },
  input: { flex: 1, minHeight: 70, fontFamily: font.ui, fontSize: 14, color: color.text, textAlignVertical: "top" },
  count: { alignSelf: "flex-end", fontFamily: font.ui, fontSize: 11, color: color.muted },
});
