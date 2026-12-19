import { Redirect, router } from "expo-router";
import { useState } from "react";
import { Platform, Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Button, Notice, Screen } from "../components/ui";
import { useAuth } from "../lib/auth";
import { config } from "../lib/config";
import { parseOrigin, useServer } from "../lib/server";
import { color, font, radius } from "../lib/theme";

// Screen 01 Welcome. "Use phone or email" starts sign-up (screen 02);
// "Log in" goes to Keycloak (password, plus OTP where enrolled). Apple and
// Google go through Keycloak with a provider hint; a server without that
// provider shows its normal sign-in form instead.
//
// Below the sign-in button testers can change which Loop server the app
// talks to (not in the design; needed so one test APK works against any
// stack). Changing the server only happens while signed out.
export default function Welcome() {
  const { ready, signedIn, signIn, error } = useAuth();
  const insets = useSafeAreaInsets();
  if (signedIn) return <Redirect href="/feed" />;
  return (
    <Screen>
      <View style={styles.column}>
        <View style={styles.collage} accessibilityElementsHidden importantForAccessibility="no-hide-descendants">
          {[0, 1, 2].map((i) => (
            <View key={i} style={[styles.tile, { opacity: 0.9 - i * 0.1 }]} />
          ))}
        </View>
        <View style={[styles.body, { paddingBottom: insets.bottom + 24 }]}>
          <Text style={styles.logo} accessibilityRole="header">
            loop<Text style={{ color: color.accent }}>.</Text>
          </Text>
          <Text style={styles.tagline}>Short videos from people worth watching. Make your own in seconds.</Text>
          {error ? <Notice title="Could not sign in" detail={error} /> : null}
          <Button label="Use phone or email" icon="person" onPress={() => router.push("/signup")} />
          {Platform.OS === "ios" ? (
            <Button label="Continue with Apple" icon="apple" variant="secondary" onPress={() => void signIn({ idpHint: "apple" })} disabled={!ready} />
          ) : null}
          <Button label="Continue with Google" icon="language" variant="secondary" onPress={() => void signIn({ idpHint: "google" })} disabled={!ready} />
          <View style={styles.loginRow}>
            <Text style={styles.loginText}>Already have an account?</Text>
            <Pressable accessibilityRole="button" accessibilityLabel="Log in" onPress={() => void signIn()} disabled={!ready} hitSlop={10}>
              <Text style={styles.loginLink}>{ready ? "Log in" : "Connecting…"}</Text>
            </Pressable>
          </View>
          {config.demo ? <Text style={styles.demo}>Demo build: sample data on this phone, no server needed. Any sign-in button opens the app as loop.tester.</Text> : <ServerSetting />}
        </View>
      </View>
    </Screen>
  );
}

function ServerSetting() {
  const { server, setOrigin } = useServer();
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState(server.origin);
  const [invalid, setInvalid] = useState(false);
  if (!editing) {
    return (
      <Pressable
        accessibilityRole="button"
        accessibilityHint="Changes which Loop server the app uses"
        onPress={() => {
          setDraft(server.origin);
          setEditing(true);
        }}
        style={styles.serverRow}
      >
        <Text style={styles.serverText} numberOfLines={1}>
          Server: {server.origin}
        </Text>
        <Text style={styles.serverLink}>Change</Text>
      </Pressable>
    );
  }
  const save = () => {
    const o = parseOrigin(draft);
    if (!o) {
      setInvalid(true);
      return;
    }
    void setOrigin(o).then(() => setEditing(false));
  };
  return (
    <View style={styles.serverEdit}>
      <Text style={styles.serverLabel} nativeID="server-label">
        Loop server address
      </Text>
      <TextInput
        accessibilityLabelledBy="server-label"
        accessibilityLabel="Loop server address"
        value={draft}
        onChangeText={(t) => {
          setDraft(t);
          setInvalid(false);
        }}
        onSubmitEditing={save}
        autoCapitalize="none"
        autoCorrect={false}
        keyboardType="url"
        placeholder="http://192.168.1.20:8080"
        placeholderTextColor={color.muted2}
        style={[styles.input, invalid && { borderColor: color.live }]}
      />
      {invalid ? <Text style={styles.serverError}>Enter an address like http://192.168.1.20:8080</Text> : null}
      <View style={styles.serverButtons}>
        <Button label="Cancel" variant="secondary" onPress={() => setEditing(false)} style={{ flex: 1 }} />
        <Button label="Save" onPress={save} style={{ flex: 1 }} />
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  column: { flex: 1 },
  collage: { flexDirection: "row", gap: 6, padding: 6, height: "28%" },
  tile: { flex: 1, backgroundColor: color.surface, borderRadius: radius.md },
  body: { flex: 1, justifyContent: "flex-end", paddingHorizontal: 24, gap: 10 },
  logo: { fontFamily: font.display, fontSize: 64, letterSpacing: -2.5, color: color.text },
  tagline: { fontFamily: font.ui, fontSize: 18, lineHeight: 26, color: color.text2, marginBottom: 20 },
  loginRow: { flexDirection: "row", justifyContent: "center", alignItems: "center", gap: 4, minHeight: 36 },
  loginText: { fontFamily: font.ui, fontSize: 13, color: color.muted },
  loginLink: { fontFamily: font.uiBold, fontSize: 13, color: color.text },
  serverRow: { flexDirection: "row", justifyContent: "center", gap: 8, minHeight: 44, alignItems: "center" },
  serverText: { fontFamily: font.ui, fontSize: 13, color: color.muted, flexShrink: 1 },
  serverLink: { fontFamily: font.uiMedium, fontSize: 13, color: color.accent },
  serverEdit: { gap: 8 },
  demo: { fontFamily: font.ui, fontSize: 13, lineHeight: 18, color: color.muted, textAlign: "center", paddingVertical: 8 },
  serverLabel: { fontFamily: font.uiMedium, fontSize: 13, color: color.text2 },
  input: {
    minHeight: 48,
    borderWidth: 1,
    borderColor: color.line2,
    borderRadius: radius.md,
    paddingHorizontal: 14,
    color: color.text,
    fontFamily: font.ui,
    fontSize: 16,
    backgroundColor: color.surface,
  },
  serverError: { fontFamily: font.ui, fontSize: 13, color: color.live },
  serverButtons: { flexDirection: "row", gap: 10 },
});
