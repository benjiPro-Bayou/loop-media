import { StyleSheet, Text, View } from "react-native";
import { Chip, Group, Header, Page, PreviewTag, Row, SectionLabel } from "../../../components/kit";
import { SettingsList } from "../../../components/SettingsList";
import { Screen } from "../../../components/ui";
import { preview, screenBars } from "../../../lib/preview";
import { color, font, radius } from "../../../lib/theme";

// Screen G9 Screen time and family pairing. Limits and reminders are kept
// on this device; usage history and family pairing need the wellbeing API
// (test builds show the design's sample week).
export default function ScreenTime() {
  return (
    <Screen>
      <Header title="Screen time" />
      <Page>
        <View style={styles.card}>
          {preview ? (
            <>
              <View style={{ flexDirection: "row", justifyContent: "space-between" }}>
                <View>
                  <Text style={styles.kicker}>Daily average · this week</Text>
                  <Text style={styles.big}>1h 12m</Text>
                </View>
                <Text style={styles.delta}>−14% vs last week</Text>
              </View>
              <View style={styles.bars} accessibilityRole="image" accessibilityLabel="Time per day this week">
                {screenBars.map(([d, h], i) => (
                  <View key={i} style={styles.barCol}>
                    <View style={[styles.bar, { height: `${h}%`, backgroundColor: i === 6 ? color.accent : color.line2 }]} />
                    <Text style={styles.day}>{d}</Text>
                  </View>
                ))}
              </View>
              <PreviewTag />
            </>
          ) : (
            <Text style={styles.kicker}>Your daily average appears here after a few days of use.</Text>
          )}
        </View>
        <SettingsList
          id="screen"
          groups={[
            {
              rows: [
                { i: "hourglass-empty", n: "Daily limit", options: ["60 min", "90 min", "120 min", "Off", "30 min", "45 min"] },
                { i: "bedtime", n: "Sleep reminder", sub: "11:00 PM", toggle: true },
                { i: "self-improvement", n: "Break reminder", sub: "Every 30 min", toggle: false },
              ],
            },
          ]}
        />
        <SectionLabel>Family pairing</SectionLabel>
        {preview ? (
          <Group style={{ padding: 4 }}>
            <Row label="Mia (teen) · linked" sub="You manage 4 settings" chevron />
            <View style={styles.chips}>
              {["Limit 45 min", "Restricted mode", "DMs off", "Search limited"].map((c) => (
                <Chip key={c} label={c} />
              ))}
            </View>
          </Group>
        ) : (
          <Group>
            <Row icon="family-restroom" label="Link a family member’s account" sub="Family pairing is coming soon" last />
          </Group>
        )}
      </Page>
    </Screen>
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
  chips: { flexDirection: "row", flexWrap: "wrap", gap: 6, padding: 10 },
});
