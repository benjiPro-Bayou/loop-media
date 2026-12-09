import { router, useLocalSearchParams } from "expo-router";
import { useState } from "react";
import { Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Group, Header, IconButton, Page, Row, SectionLabel, goBack } from "../../../components/kit";
import { Button, Notice, Screen } from "../../../components/ui";
import { toggle } from "../../../lib/engagement";
import { usePref } from "../../../lib/prefs";
import { preview, reportSubs, type MyReport } from "../../../lib/preview";
import { color, font, radius } from "../../../lib/theme";

// Screen R3 Report details. Reports go to the moderation service (S8,
// helpdesk portal). Until it exists, release builds say the report could
// not be sent; test builds continue to the confirmation (labelled Preview)
// and keep the report in "My reports" on this device.
const MAX = 300;

export default function ReportDetails() {
  const p = useLocalSearchParams<{ video?: string; creator?: string; reason?: string }>();
  const insets = useSafeAreaInsets();
  const reason = p.reason && reportSubs[p.reason] ? p.reason : "Something else";
  const subs = reportSubs[reason]!;
  const [sub, setSub] = useState(0);
  const [details, setDetails] = useState("");
  const [block, setBlock] = useState(false);
  const [mine, setMine] = usePref<MyReport[]>("reports.mine", []);
  const [failed, setFailed] = useState(false);
  const who = p.creator ?? "this account";

  function submit() {
    if (!preview) return setFailed(true);
    if (block && p.creator) toggle("block", p.creator, true);
    if (p.video) toggle("hide", p.video, true);
    const now = new Date();
    setMine([{ u: who, reason, d: `Submitted today, ${now.toLocaleTimeString([], { hour: "numeric", minute: "2-digit" })}`, status: "In review" }, ...mine]);
    router.replace({ pathname: "/report/done", params: { creator: who } });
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
        {failed ? <Notice title="Your report was not sent" detail="Reporting isn’t available on this server yet. If someone is in danger, contact local emergency services." /> : null}
      </Page>
      <View style={{ paddingHorizontal: 16, paddingBottom: Math.max(insets.bottom, 16) }}>
        <Button label="Submit report" onPress={submit} style={{ backgroundColor: color.live }} />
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
