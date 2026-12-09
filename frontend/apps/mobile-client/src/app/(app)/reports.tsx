import { unwrap, type Schemas } from "@loop/api-client";
import { useEffect, useState } from "react";
import { StyleSheet, Text, View } from "react-native";
import { Empty, Header, Page, PreviewTag, Tile } from "../../components/kit";
import { Screen } from "../../components/ui";
import { useApi } from "../../lib/api";
import { usePref } from "../../lib/prefs";
import { myReports, preview, type MyReport } from "../../lib/preview";
import { color, font, radius } from "../../lib/theme";

// Screen R5 My reports and their status, from GET /reports/mine. Test
// builds add sample reports and any sent from sample content.
const TONE: Record<MyReport["status"], { bg: string; fg: string }> = {
  "In review": { bg: color.line, fg: color.text },
  "Action taken": { bg: color.accent, fg: color.onAccent },
  Closed: { bg: color.line, fg: color.muted },
};

const STATUS: Record<Schemas["ReportStatus"], MyReport["status"]> = { open: "In review", action_taken: "Action taken", no_violation: "Closed" };
const TARGET: Record<Schemas["ReportTargetType"], string> = { video: "A video", user: "An account", comment: "A comment" };

function fromApi(r: Schemas["Report"]): MyReport {
  const when = new Date(r.decided_at ?? r.created_at).toLocaleDateString([], { month: "short", day: "numeric" });
  const outcome = r.status === "action_taken" ? " · Action taken" : r.status === "no_violation" ? " · No violation found" : "";
  return { u: TARGET[r.target_type], reason: r.reason, d: `${when}${outcome}`, status: STATUS[r.status] };
}

export default function Reports() {
  const { api } = useApi();
  const [mine] = usePref<MyReport[]>("reports.mine", []);
  const [sent, setSent] = useState<MyReport[]>([]);
  const [error, setError] = useState(false);
  useEffect(() => {
    let live = true;
    api
      .GET("/reports/mine", { params: { query: { limit: 50 } } })
      .then((r) => live && setSent(unwrap(r).items.map(fromApi)))
      .catch(() => live && setError(true));
    return () => {
      live = false;
    };
  }, [api]);
  const list = [...sent, ...(preview ? [...mine, ...myReports] : [])];
  return (
    <Screen>
      <Header title="My reports" />
      <Page>
        <PreviewTag />
        {error ? <Text style={styles.d}>Couldn’t load your reports. Check your connection.</Text> : null}
        {list.length === 0 && !error ? <Empty icon="flag" title="No reports" detail="Reports you send show up here with their status." /> : null}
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
