import { StyleSheet, Text, View } from "react-native";
import { duration, type ScreenTime as Usage } from "../lib/screenTime";
import { color, font, radius } from "../lib/theme";

// Screen time for the last 7 UTC days (ADR 0042), for the user and for a
// parent looking at a paired teen.
const DAY = ["S", "M", "T", "W", "T", "F", "S"];

/** The last 7 days as bars, with the daily average and the change. */
export function UsageCard({ usage, who = "this week" }: { usage: Usage | null; who?: string }) {
  if (!usage) return <View style={styles.card}><Text style={styles.kicker}>Loading your week…</Text></View>;
  const week = usage.days.slice(-7);
  const max = Math.max(60, ...week.map((d) => d.seconds));
  const limit = usage.daily_limit_minutes * 60;
  const change = usage.last_week_average > 0 ? Math.round(((usage.this_week_average - usage.last_week_average) / usage.last_week_average) * 100) : null;
  return (
    <View style={styles.card}>
      <View style={{ flexDirection: "row", justifyContent: "space-between" }}>
        <View>
          <Text style={styles.kicker}>Daily average · {who}</Text>
          <Text style={styles.big}>{duration(usage.this_week_average)}</Text>
        </View>
        {change !== null ? <Text style={styles.delta}>{change > 0 ? "+" : "−"}{Math.abs(change)}% vs last week</Text> : null}
      </View>
      <View style={styles.bars} accessibilityRole="image" accessibilityLabel={`Time per day: ${week.map((d) => duration(d.seconds)).join(", ")}`}>
        {week.map((d, i) => (
          <View key={d.day} style={styles.barCol}>
            <View
              style={[
                styles.bar,
                { height: `${Math.max(2, (d.seconds / max) * 100)}%`, backgroundColor: i === week.length - 1 ? color.accent : limit && d.seconds > limit ? color.live : color.line2 },
              ]}
            />
            <Text style={styles.day}>{DAY[new Date(`${d.day}T00:00:00Z`).getUTCDay()]}</Text>
          </View>
        ))}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  card: { backgroundColor: color.surface, borderRadius: radius.md, padding: 14, gap: 12 },
  kicker: { fontFamily: font.ui, fontSize: 12, color: color.muted },
  big: { fontFamily: font.display, fontSize: 26, color: color.text },
  delta: { fontFamily: font.uiBold, fontSize: 11, color: color.accent },
  bars: { flexDirection: "row", height: 90, gap: 10, alignItems: "flex-end" },
  barCol: { flex: 1, alignItems: "center", gap: 4, height: "100%", justifyContent: "flex-end" },
  bar: { width: "100%", borderRadius: 4 },
  day: { fontFamily: font.ui, fontSize: 10, color: color.muted },
});
