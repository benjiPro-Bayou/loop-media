import { router, useLocalSearchParams } from "expo-router";
import { StyleSheet, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Group, PreviewTag, Row } from "../../../components/kit";
import { Button, Icon, Screen } from "../../../components/ui";
import { toggle } from "../../../lib/engagement";
import { color, font } from "../../../lib/theme";

// Screen R4 Report submitted.
export default function ReportDone() {
  const { creator, creatorId, comment } = useLocalSearchParams<{ creator?: string; comment?: string; creatorId?: string }>();
  const insets = useSafeAreaInsets();
  const who = creator ?? "this account";
  return (
    <Screen style={{ paddingTop: insets.top, paddingBottom: Math.max(insets.bottom, 16), paddingHorizontal: 16 }}>
      <View style={styles.center}>
        <View style={styles.check}>
          <Icon name="check" size={36} tint={color.onAccent} />
        </View>
        <Text style={styles.h1} accessibilityRole="header">
          Thanks for reporting
        </Text>
        <Text style={styles.body}>{comment ? "Our team will review the comment" : "We’ve hidden this video from your feed. Our team will review it"} against the Community Guidelines and update you in your inbox.</Text>
        <View style={styles.eta}>
          <Icon name="schedule" size={14} tint={color.muted} />
          <Text style={styles.etaText}>Most reports are reviewed within 24 hours</Text>
        </View>
        <PreviewTag />
      </View>
      <Group style={{ marginBottom: 12 }}>
        <Row icon="block" label={`Block ${who}`} onPress={() => { void toggle("block", creatorId ?? who, true); router.replace("/feed"); }} />
        {comment ? null : <Row icon="visibility-off" label="See fewer videos like this" onPress={() => router.push("/settings/content")} />}
        <Row icon="receipt-long" label="View my reports" onPress={() => router.push("/reports")} last />
      </Group>
      <Button label="Back to feed" onPress={() => router.replace("/feed")} />
    </Screen>
  );
}

const styles = StyleSheet.create({
  center: { flex: 1, alignItems: "center", justifyContent: "center", gap: 12, paddingHorizontal: 8 },
  check: { width: 64, height: 64, borderRadius: 32, backgroundColor: color.accent, alignItems: "center", justifyContent: "center" },
  h1: { fontFamily: font.display, fontSize: 24, color: color.text, textAlign: "center" },
  body: { fontFamily: font.ui, fontSize: 14, lineHeight: 20, color: color.text2, textAlign: "center" },
  eta: { flexDirection: "row", alignItems: "center", gap: 6 },
  etaText: { fontFamily: font.ui, fontSize: 12, color: color.muted },
});
