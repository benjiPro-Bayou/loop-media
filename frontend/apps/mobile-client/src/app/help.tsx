import { searchHelp } from "@loop/api-client";
import { router } from "expo-router";
import { useState } from "react";
import { Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import { Empty, Header, Page, Row, Group, SectionLabel } from "../components/kit";
import { Icon, Screen } from "../components/ui";
import { useAuth } from "../lib/auth";
import { color, font, radius } from "../lib/theme";

// Help center (ADR 0067): questions and answers that can be searched. It
// opens before signing in too, from the sign-up screen.
export default function Help() {
  const { signedIn } = useAuth();
  const [text, setText] = useState("");
  const [open, setOpen] = useState<string | null>(null);
  const topics = searchHelp(text);
  return (
    <Screen>
      <Header title="Help center" />
      <Page>
        <TextInput style={styles.search} value={text} onChangeText={setText} placeholder="Search for help" placeholderTextColor={color.muted} accessibilityLabel="Search for help" returnKeyType="search" />
        {topics.map((t) => (
          <View key={t.title} style={{ gap: 8 }}>
            <SectionLabel>{t.title}</SectionLabel>
            <View style={styles.group}>
              {t.questions.map(({ q, a }) => (
                <View key={q}>
                  <Pressable style={styles.q} onPress={() => setOpen(open === q ? null : q)} accessibilityRole="button" accessibilityState={{ expanded: open === q }}>
                    <Text style={styles.qText}>{q}</Text>
                    <Icon name={open === q ? "expand-less" : "expand-more"} size={20} tint={color.muted} />
                  </Pressable>
                  {open === q ? <Text style={styles.a}>{a}</Text> : null}
                </View>
              ))}
            </View>
          </View>
        ))}
        {topics.length ? null : <Empty icon="search-off" title="No answers found" detail="Try other words, or ask our support team." />}
        {signedIn ? (
          <Group>
            <Row icon="support-agent" label="Contact support" sub="We reply in the app" onPress={() => router.push("/support")} last />
          </Group>
        ) : null}
      </Page>
    </Screen>
  );
}

const styles = StyleSheet.create({
  search: { minHeight: 44, borderRadius: radius.pill, paddingHorizontal: 16, backgroundColor: color.surface3, color: color.text, fontFamily: font.ui, fontSize: 14 },
  group: { backgroundColor: color.surface, borderRadius: radius.md, overflow: "hidden" },
  q: { flexDirection: "row", alignItems: "center", gap: 12, minHeight: 48, paddingHorizontal: 14, paddingVertical: 10 },
  qText: { flex: 1, fontFamily: font.uiMedium, fontSize: 14, color: color.text },
  a: { fontFamily: font.ui, fontSize: 14, lineHeight: 20, color: color.text2, paddingHorizontal: 14, paddingBottom: 14 },
});
