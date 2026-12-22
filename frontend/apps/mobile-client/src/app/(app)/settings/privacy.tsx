import { router } from "expo-router";
import { Header, Page } from "../../../components/kit";
import { SettingsList } from "../../../components/SettingsList";
import { Notice, Screen } from "../../../components/ui";
import { AUDIENCE, useSettings, type Settings } from "../../../lib/settings";

// Screen G5 Privacy, stored on the server (ADR 0042). Comments, mentions,
// direct messages and a private account are enforced by the server.
type Privacy = Settings["privacy"];
const opts = (...v: string[]): [string, string][] => v.map((x) => [x, AUDIENCE[x] ?? x]);
const WHO = opts("everyone", "friends", "followers", "only_me");

export default function Privacy() {
  const { settings, effective, controls, failed, update } = useSettings();
  const p = settings.privacy;
  const choose = <K extends keyof Privacy>(k: K, options: [string, string][]) => ({
    value: String(p[k]),
    options,
    set: (v: string) => update((s) => void ((s.privacy as Record<string, unknown>)[k] = v)),
  });
  const onOff = (k: keyof Privacy, on: string, off: string) => ({
    value: p[k] ? "on" : "off",
    options: [["off", off], ["on", on]] as [string, string][],
    set: (v: string) => update((s) => void ((s.privacy as Record<string, unknown>)[k] = v === "on")),
  });
  const sw = (k: keyof Privacy) => ({ on: !!p[k], set: (v: boolean) => update((s) => void ((s.privacy as Record<string, unknown>)[k] = v)) });
  return (
    <Screen>
      <Header title="Privacy" />
      <Page>
        {failed ? <Notice tone="error" title="Couldn’t reach Loop. Changes are saved when you’re back online." /> : null}
        <SettingsList
          id="privacy"
          groups={[
            {
              h: "Discoverability",
              rows: [
                { i: "lock", n: "Private account", sub: "You approve who follows you, and only they see your videos and playlists", bind: sw("private_account") },
                ...(p.private_account ? [{ i: "person-add", n: "Follow requests", go: () => router.push("/follow-requests") } as const] : []),
                { i: "person-search", n: "Suggest your account to others", bind: sw("suggest_account") },
                { i: "contacts", n: "Sync contacts", toggle: false },
              ],
            },
            {
              h: "Interactions",
              rows: [
                { i: "chat", n: "Comments", choice: choose("comments", WHO) },
                { i: "alternate-email", n: "Mentions and tags", choice: choose("mentions", opts("friends", "everyone", "no_one")) },
                { i: "view-column", n: "Duet", choice: choose("duet", WHO) },
                { i: "content-cut", n: "Stitch", choice: choose("stitch", opts("followers", "everyone", "friends", "only_me")) },
                { i: "download", n: "Downloads", choice: onOff("downloads", "On", "Off") },
                {
                  i: "send",
                  n: "Direct messages",
                  choice: { ...choose("direct_messages", opts("friends", "everyone", "no_one")), value: effective.privacy.direct_messages },
                  locked: controls?.direct_messages_off ? "Turned off by your parent" : undefined,
                },
              ],
            },
            {
              h: "Safety",
              rows: [
                { i: "favorite", n: "Liked videos", choice: onOff("liked_videos_public", "Everyone", "Only me") },
                { i: "block", n: "Blocked accounts", go: () => router.push("/settings/blocked") },
              ],
            },
          ]}
        />
      </Page>
    </Screen>
  );
}
