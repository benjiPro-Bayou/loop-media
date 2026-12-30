import { unwrap, type Schemas } from "@loop/api-client";
import { useRouter } from "expo-router";
import { useState } from "react";
import { StyleSheet, Text, View } from "react-native";
import { useApi } from "../lib/api";
import { useAuth } from "../lib/auth";
import { closedText } from "../lib/closure";
import { color, font } from "../lib/theme";
import { Button, Icon, Notice, Screen } from "./ui";

/** All an account its owner closed can open (ADR 0066): bring it back, or
 * sign out. */
export function ClosedAccount({ me, closure }: { me: Schemas["User"]; closure: Schemas["AccountClosure"] }) {
  const { api, setMe } = useApi();
  const { signOut } = useAuth();
  const router = useRouter();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(false);
  const text = closedText(closure);
  async function reopen() {
    setBusy(true);
    setError(false);
    try {
      unwrap(await api.DELETE("/users/me/closure"));
      const { closure: _, ...open } = me;
      setMe(open);
    } catch {
      setError(true);
      setBusy(false);
    }
  }
  return (
    <Screen style={styles.screen}>
      <Icon name={closure.kind === "deletion" ? "delete" : "pause-circle"} size={40} tint={color.accent} />
      <Text style={styles.h} accessibilityRole="header">
        {text.title}
      </Text>
      <Text style={styles.p}>{text.detail}</Text>
      {error ? <Notice title="That didn’t work" detail="Please try again." /> : null}
      <View style={{ alignSelf: "stretch", gap: 10 }}>
        <Button label={text.back} onPress={() => void reopen()} busy={busy} />
        <Button label="Sign out" variant="secondary" onPress={() => void signOut().then(() => router.replace("/"))} />
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  screen: { alignItems: "center", justifyContent: "center", padding: 28, gap: 16 },
  h: { fontFamily: font.display, fontSize: 24, color: color.text, textAlign: "center" },
  p: { fontFamily: font.ui, fontSize: 15, lineHeight: 22, color: color.text2, textAlign: "center" },
});
