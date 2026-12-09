import { useState } from "react";
import { Pressable, StyleSheet, Text, View } from "react-native";
import { Empty, Header, IconButton, Page, PreviewTag, Tabs, Tile } from "../../components/kit";
import { Icon, Screen } from "../../components/ui";
import { kpis, preview, topPosts, viewBars } from "../../lib/preview";
import { color, font, radius } from "../../lib/theme";

// Screen 21 Creator analytics. Figures come from the analytics service
// (ClickHouse phase); test builds show the design's sample week.
const TABS = ["Overview", "Content", "Followers", "LIVE"] as const;
const RANGES = ["Last 7 days", "Last 28 days", "Last 60 days"];

export default function Analytics() {
  const [tab, setTab] = useState<(typeof TABS)[number]>("Overview");
  const [range, setRange] = useState(0);
  return (
    <Screen>
      <Header title="Analytics" right={<IconButton icon="info-outline" label="About analytics" />} />
      <Tabs tabs={TABS} value={tab} onChange={setTab} />
      <Page>
        <Pressable style={styles.range} onPress={() => setRange((r) => (r + 1) % RANGES.length)} accessibilityRole="button" accessibilityLabel={`Date range: ${RANGES[range]}`}>
          <Text style={styles.rangeText}>{RANGES[range]}</Text>
          <Icon name="expand-more" size={18} />
        </Pressable>
        {!preview ? (
          <Empty icon="insights" title="No analytics yet" detail="Views, likes and follower trends appear once analytics is turned on for this server." />
        ) : tab !== "Overview" ? (
          <Empty icon="insights" title={`${tab} analytics`} detail="Detailed breakdowns arrive with the analytics service." />
        ) : (
          <>
            <PreviewTag />
            <View style={styles.kpis}>
              {kpis.map((k) => (
                <View key={k.n} style={styles.kpi}>
                  <Text style={styles.kpiN}>{k.n}</Text>
                  <Text style={styles.kpiV}>{k.v}</Text>
                  <Text style={[styles.kpiD, { color: k.up ? color.accent : color.live }]}>{k.d}</Text>
                </View>
              ))}
            </View>
            <View style={styles.card}>
              <Text style={styles.cardTitle}>Video views</Text>
              <View style={styles.bars} accessibilityRole="image" accessibilityLabel="Video views per day">
                {viewBars.map(([d, h], i) => (
                  <View key={i} style={styles.barCol}>
                    <View style={[styles.bar, { height: `${h}%`, backgroundColor: i === 4 ? color.accent : color.line2 }]} />
                    <Text style={styles.day}>{d}</Text>
                  </View>
                ))}
              </View>
            </View>
            <Text style={styles.cardTitle}>Top posts</Text>
            <View style={{ flexDirection: "row", gap: 6 }}>
              {topPosts.map((v) => (
                <Tile key={v} style={styles.post} label={v} />
              ))}
            </View>
          </>
        )}
      </Page>
    </Screen>
  );
}

const styles = StyleSheet.create({
  range: { flexDirection: "row", alignItems: "center", gap: 4, alignSelf: "flex-start", backgroundColor: color.surface3, borderRadius: radius.sm, paddingHorizontal: 12, minHeight: 36 },
  rangeText: { fontFamily: font.uiBold, fontSize: 13, color: color.text },
  kpis: { flexDirection: "row", flexWrap: "wrap", gap: 8 },
  kpi: { width: "48.5%", flexGrow: 1, backgroundColor: color.surface, borderRadius: radius.md, padding: 12, gap: 2 },
  kpiN: { fontFamily: font.ui, fontSize: 11, color: color.muted },
  kpiV: { fontFamily: font.display, fontSize: 22, color: color.text },
  kpiD: { fontFamily: font.uiBold, fontSize: 11 },
  card: { backgroundColor: color.surface, borderRadius: radius.md, padding: 14, gap: 12 },
  cardTitle: { fontFamily: font.uiBold, fontSize: 14, color: color.text },
  bars: { flexDirection: "row", height: 120, gap: 10, alignItems: "flex-end" },
  barCol: { flex: 1, alignItems: "center", gap: 4, height: "100%", justifyContent: "flex-end" },
  bar: { width: "100%", borderRadius: 4 },
  day: { fontFamily: font.ui, fontSize: 10, color: color.muted },
  post: { flex: 1, aspectRatio: 0.85, borderRadius: radius.sm },
});
