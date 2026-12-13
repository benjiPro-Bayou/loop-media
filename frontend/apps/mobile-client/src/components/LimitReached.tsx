import { useState } from "react";
import { Modal, StyleSheet, Text, View } from "react-native";
import { duration, useTodaySeconds } from "../lib/screenTime";
import { useSettings } from "../lib/settings";
import { color, font, radius } from "../lib/theme";
import { Button, Icon } from "./ui";

// The daily screen-time limit (ADR 0042): once today's time passes it, a
// reminder covers the app. "15 more minutes" snoozes it; a parent's limit
// says so.
const SNOOZE_S = 15 * 60;

export function LimitReached() {
  const { effective, controls } = useSettings();
  const seconds = useTodaySeconds();
  const [snoozedAt, setSnoozedAt] = useState(0);
  const limit = effective.wellbeing.daily_limit_minutes * 60;
  const show = limit > 0 && seconds >= limit && (snoozedAt === 0 || seconds >= snoozedAt + SNOOZE_S);
  return (
    <Modal visible={show} transparent animationType="fade" onRequestClose={() => setSnoozedAt(seconds)}>
      <View style={styles.scrim}>
        <View style={styles.card} accessibilityViewIsModal accessibilityRole="alert">
          <Icon name="hourglass-empty" size={32} tint={color.accent} />
          <Text style={styles.h}>Time for a break</Text>
          <Text style={styles.p}>
            You’ve used Loop for {duration(seconds)} today. Your daily limit is {duration(limit)}
            {controls && controls.daily_limit_minutes > 0 ? ", set by your parent." : "."}
          </Text>
          <Button label="15 more minutes" onPress={() => setSnoozedAt(seconds)} />
        </View>
      </View>
    </Modal>
  );
}

const styles = StyleSheet.create({
  scrim: { flex: 1, backgroundColor: "rgba(0,0,0,0.85)", alignItems: "center", justifyContent: "center", padding: 24 },
  card: { width: "100%", maxWidth: 360, backgroundColor: color.surface, borderRadius: radius.md, padding: 24, gap: 14, alignItems: "center" },
  h: { fontFamily: font.display, fontSize: 22, color: color.text },
  p: { fontFamily: font.ui, fontSize: 14, lineHeight: 20, color: color.text2, textAlign: "center" },
});
