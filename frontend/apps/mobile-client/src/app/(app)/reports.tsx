import { StyleSheet, Text, View } from "react-native";
import { Empty, Header, Page, PreviewTag, Tile } from "../../components/kit";
import { Screen } from "../../components/ui";
import { usePref } from "../../lib/prefs";
import { myReports, preview, type MyReport } from "../../lib/preview";
import { color, font, radius } from "../../lib/theme";

// Screen R5 My reports and their status.
const TONE: Record<MyReport["status"], { bg: string; fg: string }> = {
  "In review": { bg: color.line, fg: color.text },
  "Action taken": { bg: color.accent, fg: color.onAccent },
  Closed: { bg: color.line, fg: color.muted },
};

export default function Reports() {
  const [mine] = usePref<MyReport[]>("reports.mine", []);
  const list = [...mine, ...(preview ? myReports : [])];
  return (
    <Screen>
      <Header title="My reports" />
      <Page>
        <PreviewTag />
        {list.length === 0 ? <Empty icon="flag" title="No reports" detail="Reports you send show up here with their status." /> : null}
        {list.map((r, i) => (
          <View key={i} style={styles.card}>
            <Tile style={styles.thumb} a11y="Reported video" />
            <View style={{ flex: 1, gap: 3 }}>
              <Text style={styles.u}>{r.u}</Text>
              <Text style={styles.reason}>{r.reason}</Text>
              <Text style={styles.d}>{r.d}</Text>
            </View>
            <View style={[styles.pill, { backgroundColor: TONE[r.status].bg }]}>
              <Text style={[styles.pillText, { color: TONE[r.status].fg }]}>{r.status}</Text>
            </View>
          </View>
        ))}
        {list.length ? <Text style={styles.d}>If you disagree with a decision, open the report to request another review.</Text> : null}
      </Page>
    </Screen>
  );
}

const styles = StyleSheet.create({
  card: { flexDirection: "row", gap: 12, backgroundColor: color.surface, borderRadius: radius.md, padding: 10, alignItems: "flex-start" },
  thumb: { width: 48, height: 64, borderRadius: 6 },
  u: { fontFamily: font.uiBold, fontSize: 14, color: color.text },
  reason: { fontFamily: font.ui, fontSize: 13, color: color.text2 },
  d: { fontFamily: font.ui, fontSize: 11, color: color.muted },
  pill: { borderRadius: radius.pill, paddingHorizontal: 8, paddingVertical: 3 },
  pillText: { fontFamily: font.uiBold, fontSize: 10 },
});
