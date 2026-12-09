import { Header, Page } from "../../../components/kit";
import { SettingsList } from "../../../components/SettingsList";
import { Screen } from "../../../components/ui";

// Screen G7 Notifications (Shop's order and deal rows are out of the first
// release). Kept on this device until the notifications service (S8).
export default function Notifications() {
  return (
    <Screen>
      <Header title="Notifications" />
      <Page>
        <SettingsList
          id="notif"
          groups={[
            {
              h: "Interactions",
              rows: [
                { i: "favorite", n: "Likes", toggle: true },
                { i: "chat", n: "Comments", toggle: true },
                { i: "person-add", n: "New followers", toggle: true },
                { i: "alternate-email", n: "Mentions and tags", toggle: true },
              ],
            },
            {
              h: "Messages & LIVE",
              rows: [
                { i: "send", n: "Direct messages", toggle: true },
                { i: "sensors", n: "Accounts you follow go LIVE", sub: "Only creators you watch often", toggle: true },
              ],
            },
            {
              h: "Schedule",
              rows: [
                { i: "bedtime", n: "Quiet hours", options: ["Off", "10 PM – 7 AM", "11 PM – 8 AM"] },
                { i: "summarize", n: "Weekly summary", options: ["Mondays", "Off"] },
              ],
            },
          ]}
        />
      </Page>
    </Screen>
  );
}
