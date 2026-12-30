import { unwrap } from "@loop/api-client";
import { useLocalSearchParams } from "expo-router";
import { useState } from "react";
import { StyleSheet, Text, TextInput, View } from "react-native";
import { Header, Page } from "../../../components/kit";
import { Button, Notice, Screen } from "../../../components/ui";
import { useApi } from "../../../lib/api";
import { CLOSING, type Closing } from "../../../lib/closure";
import { color, font, radius } from "../../../lib/theme";

// Asks before closing the account (ADR 0066). Deleting needs the username
// typed. Afterwards the signed-in layout shows ClosedAccount.
export default function CloseAccount() {
  const kind: Closing = useLocalSearchParams<{ kind?: string }>().kind === "deactivated" ? "deactivated" : "deletion";
  const { api, me, setMe } = useApi();
  const [typed, setTyped] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const text = CLOSING[kind];
  const sure = kind === "deactivated" || (!!me && typed.trim().replace(/^@/, "").toLowerCase() === me.handle);
  async function close() {
    if (!me) return;
    setBusy(true);
    setError(null);
    try {
      setMe({ ...me, closure: unwrap(await api.PUT("/users/me/closure", { body: { kind } })) });
    } catch (e) {
      setError(e instanceof Error ? e.message : "Please try again.");
      setBusy(false);
    }
  }
  return (
    <Screen>
      <Header title={text.title} />
      <Page>
        <View style={{ gap: 12 }}>
          {text.points.map((p) => (
            <Text key={p} style={styles.p}>
              {p}
            </Text>
          ))}
        </View>
        {kind === "deletion" && me ? (
          <View style={{ gap: 8 }}>
            <Text style={styles.label}>Type your username, {me.handle}, to confirm</Text>
            <TextInput
              accessibilityLabel="Your username"
              value={typed}
              onChangeText={setTyped}
              autoCapitalize="none"
              autoCorrect={false}
              style={styles.input}
              placeholderTextColor={color.text2}
            />
          </View>
        ) : null}
        {error ? <Notice title="Your account is still open" detail={error} /> : null}
        <Button label={text.button} onPress={() => void close()} disabled={!sure} busy={busy} />
      </Page>
    </Screen>
  );
}

const styles = StyleSheet.create({
  p: { fontFamily: font.ui, fontSize: 15, lineHeight: 22, color: color.text },
  label: { fontFamily: font.uiMedium, fontSize: 14, color: color.text2 },
  input: { fontFamily: font.ui, fontSize: 16, color: color.text, backgroundColor: color.surface, borderRadius: radius.md, paddingHorizontal: 14, minHeight: 48 },
});
