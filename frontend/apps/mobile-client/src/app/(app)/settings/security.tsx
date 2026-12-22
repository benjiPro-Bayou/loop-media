import { StyleSheet, Text, View } from "react-native";
import { useChangePassword } from "../../../components/ChangePassword";
import { Header, Page } from "../../../components/kit";
import { SettingsList } from "../../../components/SettingsList";
import { Icon, Screen } from "../../../components/ui";
import { openAccountConsole } from "../../../lib/account";
import { useServer } from "../../../lib/server";
import { color, font, radius } from "../../../lib/theme";

// Screen G6 Security. Two-step verification, passkeys, devices and
// recovery are managed in the identity provider's account console.
export default function Security() {
  const { server } = useServer();
  const kc = (s: string) => () => openAccountConsole(server, s);
  const password = useChangePassword();
  return (
    <Screen>
      <Header title="Security" />
      <Page>
        {password.notice}
        <View style={styles.banner}>
          <Icon name="verified-user" tint={color.accent} />
          <View style={{ flex: 1 }}>
            <Text style={styles.title}>Check how your account is protected</Text>
            <Text style={styles.sub}>Turn on 2-step verification or add a passkey in your account settings.</Text>
          </View>
        </View>
        <SettingsList
          id="security"
          groups={[
            {
              h: "Protection",
              rows: [
                password.row,
                { i: "notifications-active", n: "Security alerts", sample: "1 new" },
                { i: "phonelink-lock", n: "2-step verification", sample: "Authenticator", go: kc("account-security/signing-in") },
                { i: "key", n: "Passkeys", sample: "1 saved", go: kc("account-security/signing-in") },
                { i: "save", n: "Save login info", toggle: true },
              ],
            },
            { h: "Devices", rows: [{ i: "devices", n: "Where you’re signed in", go: kc("account-security/device-activity") }] },
            {
              h: "Recovery",
              rows: [
                { i: "mail", n: "Recovery email", go: kc("personal-info") },
                { i: "pin", n: "Backup codes", sample: "8 left", go: kc("account-security/signing-in") },
              ],
            },
          ]}
        />
      </Page>
    </Screen>
  );
}

const styles = StyleSheet.create({
  banner: { flexDirection: "row", gap: 12, alignItems: "center", backgroundColor: "#2b3a12", borderRadius: radius.md, padding: 14 },
  title: { fontFamily: font.uiBold, fontSize: 14, color: color.text },
  sub: { fontFamily: font.ui, fontSize: 12, color: color.text2 },
});
