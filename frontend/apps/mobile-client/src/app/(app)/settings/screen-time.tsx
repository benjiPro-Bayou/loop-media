import { unwrap } from "@loop/api-client";
import { router } from "expo-router";
import { Group, Header, Page, Row, SectionLabel } from "../../../components/kit";
import { SettingsList } from "../../../components/SettingsList";
import { Screen } from "../../../components/ui";
import { UsageCard } from "../../../components/UsageCard";
import { useApi } from "../../../lib/api";
import { useLoad } from "../../../lib/discover";
import { useSettings } from "../../../lib/settings";

// Screen G9 Screen time and family pairing (ADR 0042). The week comes from
// the server, so it covers every phone signed in to the account; limits
// and reminders are stored with the account's settings.
const LIMITS: [string, string][] = [["0", "Off"], ["30", "30 min"], ["45", "45 min"], ["60", "60 min"], ["90", "90 min"], ["120", "120 min"]];

export default function ScreenTime() {
  const { api } = useApi();
  const usage = useLoad(() => api.GET("/wellbeing/usage").then(unwrap), null, [api]);
  const { settings, controls, managedBy, update } = useSettings();
  const w = settings.wellbeing;
  const parentLimit = controls && controls.daily_limit_minutes > 0 ? controls.daily_limit_minutes : 0;
  return (
    <Screen>
      <Header title="Screen time" />
      <Page>
        <UsageCard usage={usage.data} />
        <SettingsList
          id="screen"
          groups={[
            {
              rows: [
                {
                  i: "hourglass-empty",
                  n: "Daily limit",
                  choice: { value: String(w.daily_limit_minutes), options: LIMITS, set: (v) => update((s) => void (s.wellbeing.daily_limit_minutes = Number(v) as typeof w.daily_limit_minutes)) },
                  locked: parentLimit ? `${parentLimit} min, set by your parent` : undefined,
                },
                { i: "bedtime", n: "Sleep reminder", sub: "11:00 PM", bind: { on: w.sleep_reminder, set: (v) => update((s) => void (s.wellbeing.sleep_reminder = v)) } },
                { i: "self-improvement", n: "Break reminder", sub: "Every 30 min", bind: { on: w.break_reminder, set: (v) => update((s) => void (s.wellbeing.break_reminder = v)) } },
              ],
            },
          ]}
        />
        <SectionLabel>Family pairing</SectionLabel>
        <Group>
          <Row
            icon="family-restroom"
            label={managedBy ? "Managed by a parent" : "Family pairing"}
            sub={managedBy ? "See what your parent manages" : "Link a teen’s account to set their limits"}
            onPress={() => router.push("/settings/family")}
            last
          />
        </Group>
      </Page>
    </Screen>
  );
}
