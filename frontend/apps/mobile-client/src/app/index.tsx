import { Redirect } from "expo-router";
import { StyleSheet, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Button, Notice, Screen } from "../components/ui";
import { useAuth } from "../lib/auth";
import { color, font, radius } from "../lib/theme";

// Screen 01 Welcome. Sign-in goes to Keycloak (phone or email and
// password, plus OTP where enrolled). Apple and Google sign-in and
// self-registration are not enabled in the identity provider yet, so their
// buttons are not shown.
export default function Welcome() {
  const { ready, signedIn, signIn, error } = useAuth();
  const insets = useSafeAreaInsets();
  if (signedIn) return <Redirect href="/feed" />;
  return (
    <Screen>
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
        <Button label="Use phone or email" icon="person" onPress={() => void signIn()} disabled={!ready} busy={!ready} />
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  collage: { flexDirection: "row", gap: 6, padding: 6, height: "28%" },
  tile: { flex: 1, backgroundColor: color.surface, borderRadius: radius.md },
  body: { flex: 1, justifyContent: "flex-end", paddingHorizontal: 28, gap: 14 },
  logo: { fontFamily: font.display, fontSize: 64, letterSpacing: -2.5, color: color.text },
  tagline: { fontFamily: font.ui, fontSize: 18, lineHeight: 26, color: color.text2, marginBottom: 20 },
});
