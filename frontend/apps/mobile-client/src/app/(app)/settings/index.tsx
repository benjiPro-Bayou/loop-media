import { router } from "expo-router";
import { Pressable, StyleSheet, Text } from "react-native";
import { Header, Page } from "../../../components/kit";
import { SettingsList } from "../../../components/SettingsList";
import { Screen } from "../../../components/ui";
import { useAuth } from "../../../lib/auth";
import { duration, useTodaySeconds } from "../../../lib/screenTime";
import { useSettings } from "../../../lib/settings";
import { color, font } from "../../../lib/theme";

// Screen 22 Settings and privacy.
export default function Settings() {
  const { signOut } = useAuth();
  const go = (p: string) => () => router.push(p as never);
  const { settings } = useSettings();
  const today = useTodaySeconds();
  return (
    <Screen>
      <Header title="Settings and privacy" />
      <Page>
        <SettingsList
          id="settings"
          groups={[
            {
              h: "Account",
              rows: [
                { i: "person", n: "Account", go: go("/settings/account") },
                { i: "edit", n: "Edit profile", sub: "Name, bio and link", go: go("/settings/profile") },
                { i: "lock", n: "Privacy", value: settings.privacy.private_account ? "Private" : "Public", go: go("/settings/privacy") },
                { i: "shield", n: "Security & permissions", go: go("/settings/security") },
                { i: "monetization-on", n: "Coins", go: go("/coins") },
                { i: "storefront", n: "Shop", go: go("/shop") },
                { i: "receipt-long", n: "My orders", go: go("/shop/orders") },
              ],
            },
            {
              h: "Content & display",
              rows: [
                { i: "notifications", n: "Notifications", go: go("/settings/notifications") },
                { i: "tune", n: "Content preferences", go: go("/settings/content") },
                { i: "family-restroom", n: "Family pairing", go: go("/settings/family") },
                { i: "schedule", n: "Screen time", value: duration(today), go: go("/settings/screen-time") },
              ],
            },
            {
              h: "Support",
              rows: [
                { i: "support-agent", n: "Contact support", go: go("/support") },
                { i: "flag", n: "My reports", go: go("/reports") },
                { i: "verified-user", n: "Account status", go: go("/account-status") },
                { i: "help", n: "Help center" },
              ],
            },
          ]}
        />
        <Pressable
          onPress={() => void signOut().then(() => router.replace("/"))}
          accessibilityRole="button"
          accessibilityLabel="Log out"
          style={styles.logout}
        >
          <Text style={styles.logoutText}>Log out</Text>
        </Pressable>
      </Page>
    </Screen>
  );
}

const styles = StyleSheet.create({
  logout: { alignItems: "center", minHeight: 48, justifyContent: "center", marginTop: 8 },
  logoutText: { fontFamily: font.uiBold, fontSize: 14, color: color.live },
});
