import { router } from "expo-router";
import { Pressable, StyleSheet, Text } from "react-native";
import { Header, Page } from "../../../components/kit";
import { SettingsList } from "../../../components/SettingsList";
import { Screen } from "../../../components/ui";
import { useAuth } from "../../../lib/auth";
import { useLanguage } from "../../../lib/i18n";
import { duration, useTodaySeconds } from "../../../lib/screenTime";
import { useSettings } from "../../../lib/settings";
import { color, font } from "../../../lib/theme";

// Screen 22 Settings and privacy.
export default function Settings() {
  const { signOut } = useAuth();
  const go = (p: string) => () => router.push(p as never);
  const { settings } = useSettings();
  const today = useTodaySeconds();
  const { lang, t } = useLanguage();
  return (
    <Screen>
      <Header title={t("settings.title")} />
      <Page>
        <SettingsList
          id="settings"
          groups={[
            {
              h: t("settings.account"),
              rows: [
                { i: "person", n: t("settings.account"), go: go("/settings/account") },
                { i: "edit", n: "Edit profile", sub: "Name, bio and link", go: go("/settings/profile") },
                { i: "lock", n: "Privacy", value: settings.privacy.private_account ? "Private" : "Public", go: go("/settings/privacy") },
                { i: "shield", n: "Security & permissions", go: go("/settings/security") },
                { i: "monetization-on", n: "Coins", go: go("/coins") },
                { i: "storefront", n: "Shop", go: go("/shop") },
                { i: "receipt-long", n: "My orders", go: go("/shop/orders") },
              ],
            },
            {
              h: t("settings.contentDisplay"),
              rows: [
                { i: "translate", n: t("settings.language"), value: lang === "am" ? "አማርኛ" : "English", go: go("/settings/language") },
                { i: "notifications", n: t("settings.notifications"), go: go("/settings/notifications") },
                { i: "tune", n: t("settings.contentPrefs"), go: go("/settings/content") },
                { i: "family-restroom", n: "Family pairing", go: go("/settings/family") },
                { i: "schedule", n: "Screen time", value: duration(today), go: go("/settings/screen-time") },
              ],
            },
            {
              h: t("settings.support"),
              rows: [
                { i: "support-agent", n: "Contact support", go: go("/support") },
                { i: "flag", n: "My reports", go: go("/reports") },
                { i: "verified-user", n: "Account status", go: go("/account-status") },
                { i: "help", n: "Help center", go: go("/help") },
              ],
            },
          ]}
        />
        <Pressable
          onPress={() => void signOut().then(() => router.replace("/"))}
          accessibilityRole="button"
          accessibilityLabel={t("settings.logout")}
          style={styles.logout}
        >
          <Text style={styles.logoutText}>{t("settings.logout")}</Text>
        </Pressable>
      </Page>
    </Screen>
  );
}

const styles = StyleSheet.create({
  logout: { alignItems: "center", minHeight: 48, justifyContent: "center", marginTop: 8 },
  logoutText: { fontFamily: font.uiBold, fontSize: 14, color: color.live },
});
