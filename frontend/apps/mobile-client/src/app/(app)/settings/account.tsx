import { useChangePassword } from "../../../components/ChangePassword";
import { Header, Page, PreviewTag } from "../../../components/kit";
import { SettingsList } from "../../../components/SettingsList";
import { Screen } from "../../../components/ui";
import { openAccountConsole } from "../../../lib/account";
import { useApi } from "../../../lib/api";
import { useServer } from "../../../lib/server";

// Screen G4 Account. Personal details and deletion open the identity
// provider's account console; the password its own page (ADR 0061).
export default function Account() {
  const { me } = useApi();
  const { server } = useServer();
  const kc = (s = "") => () => openAccountConsole(server, s);
  const password = useChangePassword();
  return (
    <Screen>
      <Header title="Account" />
      <Page>
        <PreviewTag />
        {password.notice}
        <SettingsList
          id="account"
          groups={[
            {
              h: "Account",
              rows: [
                { i: "person", n: "Account information", sub: me ? `@${me.handle} · ${me.display_name}` : undefined, go: kc("personal-info") },
                password.row,
                { i: "verified", n: "Request verification" },
                { i: "storefront", n: "Switch to Business account" },
                { i: "badge", n: "Creator tools", sample: "Eligible" },
              ],
            },
            {
              h: "Your data",
              rows: [
                { i: "download", n: "Download your data", sample: "Ready" },
                { i: "swap-horiz", n: "Switch accounts", sample: "2" },
                { i: "pause-circle", n: "Deactivate account", go: kc() },
                { i: "delete", n: "Delete account", sub: "30-day grace period", danger: true, go: kc() },
              ],
            },
          ]}
        />
      </Page>
    </Screen>
  );
}
