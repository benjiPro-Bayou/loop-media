import { Header, Page } from "../../../components/kit";
import { SettingsList } from "../../../components/SettingsList";
import { Screen } from "../../../components/ui";
import { useSettings, type Settings } from "../../../lib/settings";

// Screen G7 Notifications (Shop's order and deal rows are out of the first
// release). Stored on the server (ADR 0042): the switches decide which
// pushes reach this account's phones; Activity always lists everything.
type Prefs = Settings["notifications"];

export default function Notifications() {
  const { settings, update } = useSettings();
  const n = settings.notifications;
  const sw = (k: keyof Prefs) => ({ on: !!n[k], set: (v: boolean) => update((s) => void ((s.notifications as Record<string, unknown>)[k] = v)) });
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
                { i: "favorite", n: "Likes", bind: sw("likes") },
                { i: "chat", n: "Comments", bind: sw("comments") },
                { i: "person-add", n: "New followers", bind: sw("new_followers") },
                { i: "alternate-email", n: "Mentions and tags", bind: sw("mentions") },
              ],
            },
            {
              h: "Messages & LIVE",
              rows: [
                { i: "send", n: "Direct messages", bind: sw("direct_messages") },
                { i: "sensors", n: "Accounts you follow go LIVE", sub: "Only creators you watch often", bind: sw("live") },
              ],
            },
            {
              h: "Schedule",
              rows: [
                {
                  i: "bedtime",
                  n: "Quiet hours",
                  choice: {
                    value: n.quiet_hours,
                    options: [["off", "Off"], ["22-07", "10 PM – 7 AM"], ["23-08", "11 PM – 8 AM"]],
                    set: (v) => update((s) => void (s.notifications.quiet_hours = v as Prefs["quiet_hours"])),
                  },
                },
                {
                  i: "summarize",
                  n: "Weekly summary",
                  choice: {
                    value: n.weekly_summary ? "on" : "off",
                    options: [["on", "Mondays"], ["off", "Off"]],
                    set: (v) => update((s) => void (s.notifications.weekly_summary = v === "on")),
                  },
                },
              ],
            },
          ]}
        />
      </Page>
    </Screen>
  );
}
