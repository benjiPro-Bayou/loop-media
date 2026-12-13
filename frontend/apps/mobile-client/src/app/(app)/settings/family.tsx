import { unwrap, type Schemas } from "@loop/api-client";
import * as Crypto from "expo-crypto";
import { useState } from "react";
import { StyleSheet, Text, TextInput, View } from "react-native";
import { Group, Header, Page, Row, SectionLabel, SmallButton } from "../../../components/kit";
import { SettingsList } from "../../../components/SettingsList";
import { Button, Notice, Screen } from "../../../components/ui";
import { UsageCard } from "../../../components/UsageCard";
import { useApi } from "../../../lib/api";
import { useLoad } from "../../../lib/discover";
import { useSettings } from "../../../lib/settings";
import { color, font, radius } from "../../../lib/theme";
import { useProfile } from "../../../lib/videos";

// Family pairing (ADR 0042). A parent makes a one-time code; the teen types
// it on their phone. The parent then sets the teen's daily limit,
// restricted mode, messages and search, and sees their screen time. Either
// side can unpair.
type Link = Schemas["FamilyLink"];
type Controls = Schemas["FamilyControls"];
const LIMITS: [string, string][] = [["0", "Teen’s own"], ["30", "30 min"], ["45", "45 min"], ["60", "60 min"], ["90", "90 min"], ["120", "120 min"]];

export default function Family() {
  const { api } = useApi();
  const fam = useLoad(() => api.GET("/family/links").then(unwrap), { teens: [] } as Schemas["Family"], [api]);
  const settings = useSettings();
  const [code, setCode] = useState<Schemas["FamilyInvite"] | null>(null);
  const [entry, setEntry] = useState("");
  const [error, setError] = useState<string | null>(null);
  const done = () => {
    setError(null);
    fam.reload();
    settings.reload();
  };
  const fail = (e: Error) => setError(e.message);
  const invite = () =>
    api
      .POST("/family/invites", { params: { header: { "Idempotency-Key": Crypto.randomUUID() } } })
      .then(unwrap)
      .then(setCode)
      .catch(fail);
  const join = () =>
    api
      .POST("/family/links", { params: { header: { "Idempotency-Key": Crypto.randomUUID() } }, body: { code: entry.trim() } })
      .then(unwrap)
      .then(() => {
        setEntry("");
        done();
      })
      .catch(fail);
  const unpair = (teen: string) =>
    api
      .DELETE("/family/links/{teen_id}", { params: { path: { teen_id: teen } } })
      .then(unwrap)
      .then(done)
      .catch(fail);
  const parent = fam.data.parent;
  return (
    <Screen>
      <Header title="Family pairing" />
      <Page>
        {error ? <Notice title={error} /> : null}
        {parent ? (
          <ManagedBy link={parent} onUnpair={() => void unpair(parent.teen_id)} />
        ) : (
          <>
            <SectionLabel>Link a teen’s account</SectionLabel>
            <Group style={{ padding: 14, gap: 10 }}>
              <Text style={styles.p}>Get a code here, then on your teen’s phone open Settings, Screen time, Family pairing and type it in. Codes work once, for 15 minutes.</Text>
              {code ? (
                <View style={styles.codeBox} accessibilityLabel={`Pairing code ${code.code.split("").join(" ")}`}>
                  <Text style={styles.code} selectable>
                    {code.code}
                  </Text>
                  <Text style={styles.small}>Valid until {new Date(code.expires_at).toLocaleTimeString([], { hour: "numeric", minute: "2-digit" })}</Text>
                </View>
              ) : null}
              <Button label={code ? "Get a new code" : "Get a pairing code"} variant={code ? "secondary" : "primary"} onPress={() => void invite()} />
            </Group>
            {fam.data.teens.map((t) => (
              <Teen key={t.teen_id} link={t} onError={fail} onUnpair={() => void unpair(t.teen_id)} />
            ))}
            {fam.data.teens.length === 0 ? (
              <>
                <SectionLabel>Pair with a parent</SectionLabel>
                <Group style={{ padding: 14, gap: 10 }}>
                  <TextInput
                    style={styles.input}
                    value={entry}
                    onChangeText={setEntry}
                    placeholder="Parent’s code, e.g. K7QM-4XRT"
                    placeholderTextColor={color.muted}
                    autoCapitalize="characters"
                    autoCorrect={false}
                    maxLength={12}
                    accessibilityLabel="Parent’s pairing code"
                  />
                  <Button label="Pair" disabled={entry.trim().length < 8} onPress={() => void join()} />
                </Group>
              </>
            ) : null}
          </>
        )}
      </Page>
    </Screen>
  );
}

function ManagedBy({ link, onUnpair }: { link: Link; onUnpair: () => void }) {
  const { profile } = useProfile(link.parent_id, { fresh: false });
  const [sure, setSure] = useState(false);
  const c = link.controls;
  const on = [
    c.daily_limit_minutes ? `Limit ${c.daily_limit_minutes} min` : null,
    c.restricted_mode ? "Restricted mode" : null,
    c.direct_messages_off ? "Messages off" : null,
    c.search_limited ? "Search limited" : null,
  ].filter(Boolean);
  return (
    <>
      <SectionLabel>Your parent</SectionLabel>
      <Group>
        <Row icon="family-restroom" label={profile ? `${profile.display_name} (@${profile.handle})` : "Your parent"} sub={on.length ? on.join(" · ") : "No controls set"} />
        <Row icon="link-off" label={sure ? "Tap again to unpair" : "Unpair"} sub="Your parent will no longer manage this account" tint={color.live} onPress={() => (sure ? onUnpair() : setSure(true))} last />
      </Group>
    </>
  );
}

function Teen({ link, onError, onUnpair }: { link: Link; onError: (e: Error) => void; onUnpair: () => void }) {
  const { api } = useApi();
  const { profile } = useProfile(link.teen_id, { fresh: false });
  const [c, setC] = useState<Controls>(link.controls);
  const usage = useLoad(() => api.GET("/family/links/{teen_id}/usage", { params: { path: { teen_id: link.teen_id } } }).then(unwrap), null, [api, link.teen_id]);
  const [sure, setSure] = useState(false);
  const change = (next: Controls) => {
    const before = c;
    setC(next);
    api
      .PUT("/family/links/{teen_id}/controls", { params: { path: { teen_id: link.teen_id } }, body: next })
      .then(unwrap)
      .then((l) => setC(l.controls))
      .catch((e: Error) => {
        setC(before);
        onError(e);
      });
  };
  const sw = (k: "restricted_mode" | "direct_messages_off" | "search_limited") => ({ on: c[k], set: (v: boolean) => change({ ...c, [k]: v }) });
  const name = profile ? profile.display_name : "Teen";
  return (
    <>
      <SectionLabel>{`${name} · linked`}</SectionLabel>
      <UsageCard usage={usage.data} who={name} />
      <SettingsList
        id={`family.${link.teen_id}`}
        groups={[
          {
            rows: [
              {
                i: "hourglass-empty",
                n: "Daily limit",
                choice: { value: String(c.daily_limit_minutes), options: LIMITS, set: (v) => change({ ...c, daily_limit_minutes: Number(v) as Controls["daily_limit_minutes"] }) },
              },
              { i: "shield", n: "Restricted mode", bind: sw("restricted_mode") },
              { i: "send", n: "Turn off direct messages", bind: sw("direct_messages_off") },
              { i: "search-off", n: "Limit search", sub: "No people or LIVE results", bind: sw("search_limited") },
            ],
          },
        ]}
      />
      <View style={{ alignItems: "flex-start" }}>
        <SmallButton label={sure ? "Tap again to unpair" : "Unpair"} tone="surface" onPress={() => (sure ? onUnpair() : setSure(true))} />
      </View>
    </>
  );
}

const styles = StyleSheet.create({
  p: { fontFamily: font.ui, fontSize: 13, lineHeight: 18, color: color.text2 },
  codeBox: { alignItems: "center", gap: 4, paddingVertical: 8, backgroundColor: color.surface3, borderRadius: radius.md },
  code: { fontFamily: font.display, fontSize: 28, letterSpacing: 4, color: color.text },
  small: { fontFamily: font.ui, fontSize: 11, color: color.muted },
  input: { minHeight: 44, backgroundColor: color.surface3, borderRadius: radius.md, paddingHorizontal: 12, color: color.text, fontFamily: font.display, fontSize: 16 },
});
