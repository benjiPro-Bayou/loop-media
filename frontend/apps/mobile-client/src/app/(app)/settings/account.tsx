import { unwrap } from "@loop/api-client";
import { useRouter } from "expo-router";
import { useState } from "react";
import { useChangePassword } from "../../../components/ChangePassword";
import { Header, Page, PreviewTag } from "../../../components/kit";
import { SettingsList } from "../../../components/SettingsList";
import { Notice, Screen } from "../../../components/ui";
import { openAccountConsole } from "../../../lib/account";
import { useApi } from "../../../lib/api";
import { saveFile } from "../../../lib/saveFile";
import { useServer } from "../../../lib/server";

// Screen G4 Account. Personal details open the identity provider's account
// console; the password its own page (ADR 0061). Closing the account and
// downloading its data are Loop's own (ADR 0066).
export default function Account() {
  const { api, me } = useApi();
  const router = useRouter();
  const [data, setData] = useState<"idle" | "busy" | "saved" | "error">("idle");
  const { server } = useServer();
  const kc = (s = "") => () => openAccountConsole(server, s);
  const password = useChangePassword();
  async function download() {
    if (data === "busy") return;
    setData("busy");
    try {
      const all = unwrap(await api.GET("/users/me/export"));
      setData((await saveFile("loop-data.json", "application/json", JSON.stringify(all, null, 2))) ? "saved" : "idle");
    } catch {
      setData("error");
    }
  }
  const close = (kind: string) => () => router.push({ pathname: "/settings/close-account", params: { kind } });
  return (
    <Screen>
      <Header title="Account" />
      <Page>
        <PreviewTag />
        {password.notice}
        {data === "saved" ? <Notice tone="ok" title="Your data was saved" detail="loop-data.json" /> : null}
        {data === "error" ? <Notice title="Your data was not saved" detail="Please try again." /> : null}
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
                { i: "download", n: "Download your data", sub: data === "busy" ? "Collecting…" : "Everything Loop keeps about you, as a file", go: () => void download() },
                { i: "swap-horiz", n: "Switch accounts", sample: "2" },
                { i: "pause-circle", n: "Deactivate account", sub: "Hide it until you come back", go: close("deactivated") },
                { i: "delete", n: "Delete account", sub: "30-day grace period", danger: true, go: close("deletion") },
              ],
            },
          ]}
        />
      </Page>
    </Screen>
  );
}
