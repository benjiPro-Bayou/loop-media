import { router } from "expo-router";
import { Header, Page } from "../../../components/kit";
import { SettingsList } from "../../../components/SettingsList";
import { Screen } from "../../../components/ui";

// Screen G5 Privacy. Choices are kept on this device until the privacy
// settings API (S6) enforces them on the server.
const WHO = ["Everyone", "Friends", "Followers", "Only me"];
export default function Privacy() {
  return (
    <Screen>
      <Header title="Privacy" />
      <Page>
        <SettingsList
          id="privacy"
          groups={[
            {
              h: "Discoverability",
              rows: [
                { i: "lock", n: "Private account", sub: "Only approved followers see your videos", toggle: false },
                { i: "person-search", n: "Suggest your account to others", toggle: true },
                { i: "contacts", n: "Sync contacts", toggle: false },
              ],
            },
            {
              h: "Interactions",
              rows: [
                { i: "chat", n: "Comments", options: WHO },
                { i: "alternate-email", n: "Mentions and tags", options: ["Friends", "Everyone", "No one"] },
                { i: "view-column", n: "Duet", options: WHO },
                { i: "content-cut", n: "Stitch", options: ["Followers", "Everyone", "Friends", "Only me"] },
                { i: "download", n: "Downloads", options: ["Off", "On"] },
                { i: "send", n: "Direct messages", options: ["Friends", "Everyone", "No one"] },
              ],
            },
            {
              h: "Safety",
              rows: [
                { i: "favorite", n: "Liked videos", options: ["Only me", "Everyone"] },
                { i: "block", n: "Blocked accounts", sample: "12", go: () => router.push("/reports") },
              ],
            },
          ]}
        />
      </Page>
    </Screen>
  );
}
