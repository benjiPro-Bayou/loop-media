import { unwrap, type components } from "@loop/api-client";
import { router, useFocusEffect } from "expo-router";
import { useCallback, useState } from "react";
import { StyleSheet, Text, View } from "react-native";
import { Empty, Header, Page, SectionLabel, SmallButton } from "../../components/kit";
import { Icon, Screen } from "../../components/ui";
import { useApi } from "../../lib/api";
import { color, font, radius } from "../../lib/theme";

// Account status: the caller's standing, strikes, removed videos and
// appeals (GET /account/status). Suspended and banned accounts can still
// open this screen and file an appeal (ADR 0023).
type Status = components["schemas"]["AccountStatus"];
type Appeal = components["schemas"]["Appeal"];

const STANDING: Record<string, { title: string; detail: string }> = {
  restricted: { title: "Restricted", detail: "You can watch and browse, but you can’t post, comment, message or go live." },
  suspended: { title: "Suspended", detail: "You can’t use Loop until the suspension ends. You can still appeal and contact support." },
  banned: { title: "Banned", detail: "Your account was closed for serious or repeated violations. You can appeal once." },
};

const APPEAL: Record<Appeal["status"], { label: string; bg: string; fg: string }> = {
  pending: { label: "In review", bg: color.surface2, fg: color.text },
  escalated: { label: "In review", bg: color.surface2, fg: color.text },
  upheld: { label: "Decision kept", bg: color.surface2, fg: color.muted },
  overturned: { label: "Reversed", bg: color.accent, fg: color.onAccent },
};

function shortDate(iso: string) {
  return new Date(iso).toLocaleDateString(undefined, { day: "numeric", month: "short", year: "numeric" });
}

export default function AccountStatus() {
  const { api } = useApi();
  const [s, setS] = useState<Status | null>(null);
  const [error, setError] = useState(false);
  useFocusEffect(
    useCallback(() => {
      let live = true;
      api
        .GET("/account/status")
        .then((r) => {
          if (!live) return;
          setS(unwrap(r));
          setError(false);
        })
        .catch(() => live && setError(true));
      return () => {
        live = false;
      };
    }, [api]),
  );
  const open = (a: Appeal["target_type"], id?: string) => s?.appeals.find((x) => x.target_type === a && (a === "account" || x.target_id === id) && (x.status === "pending" || x.status === "escalated"));
  const appealed = (a: Appeal["target_type"], id?: string) => s?.appeals.some((x) => x.target_type === a && (a === "account" || x.target_id === id));
  const st = s?.standing ? STANDING[s.standing.status] : null;
  return (
    <Screen>
      <Header title="Account status" />
      <Page>
        {error ? <Text style={styles.d}>Couldn’t load your account status. Check your connection.</Text> : null}
        {s ? (
          <>
            <View style={[styles.card, { borderColor: st ? color.live : color.accent }]}>
              <Icon name={st ? "gavel" : "verified-user"} size={26} tint={st ? color.live : color.accent} />
              <View style={{ flex: 1, gap: 4 }}>
                <Text style={styles.title}>{st ? st.title : "Good standing"}</Text>
                <Text style={styles.d}>
                  {st
                    ? `${st.detail} Reason: ${s.standing!.reason}.${s.standing!.until ? ` Ends ${shortDate(s.standing!.until)}.` : ""}`
                    : "No restrictions on your account."}
                </Text>
                <Text style={styles.d}>
                  {s.strikes === 1 ? "1 strike" : `${s.strikes} strikes`} in the last 90 days
                </Text>
                {st && !appealed("account") ? (
                  <SmallButton
                    label="Appeal"
                    tone="accent"
                    style={{ alignSelf: "flex-start", marginTop: 4 }}
                    onPress={() => router.push({ pathname: "/appeal", params: { type: "account", reason: s.standing!.reason } })}
                  />
                ) : st && open("account") ? (
                  <Text style={styles.d}>Your appeal is being reviewed by a different moderator.</Text>
                ) : null}
              </View>
            </View>

            <SectionLabel>Removed videos</SectionLabel>
            {s.removed_videos.length === 0 ? <Text style={styles.d}>None.</Text> : null}
            {s.removed_videos.map((v) => (
              <View key={v.video_id} style={styles.row}>
                <Icon name="block" size={22} tint={color.muted} />
                <View style={{ flex: 1, gap: 3 }}>
                  <Text style={styles.subject} numberOfLines={1}>
                    {v.caption || "Untitled video"}
                  </Text>
                  <Text style={styles.d}>
                    {v.reason} · removed {shortDate(v.removed_at)}
                  </Text>
                </View>
                {appealed("video", v.video_id) ? (
                  <Text style={styles.d}>{open("video", v.video_id) ? "Appealed" : "Decided"}</Text>
                ) : (
                  <SmallButton
                    label="Appeal"
                    onPress={() => router.push({ pathname: "/appeal", params: { type: "video", id: v.video_id, reason: v.reason } })}
                  />
                )}
              </View>
            ))}

            <SectionLabel>Appeals</SectionLabel>
            {s.appeals.length === 0 ? (
              <Empty icon="gavel" title="No appeals" detail="If we removed your video or limited your account by mistake, appeal and a different moderator reviews it." />
            ) : null}
            {s.appeals.map((a) => (
              <View key={a.id} style={styles.row}>
                <Icon name={a.target_type === "video" ? "videocam" : "person"} size={22} tint={color.muted} />
                <View style={{ flex: 1, gap: 3 }}>
                  <Text style={styles.subject} numberOfLines={1}>
                    {a.target_type === "video" ? "Video removal" : `Account ${a.original_action}`} · {a.original_reason}
                  </Text>
                  <Text style={styles.d}>
                    Filed {shortDate(a.created_at)}
                    {a.decision_note ? ` · ${a.decision_note}` : ""}
                  </Text>
                </View>
                <View style={[styles.pill, { backgroundColor: APPEAL[a.status].bg }]}>
                  <Text style={[styles.pillText, { color: APPEAL[a.status].fg }]}>{APPEAL[a.status].label}</Text>
                </View>
              </View>
            ))}
          </>
        ) : null}
      </Page>
    </Screen>
  );
}

const styles = StyleSheet.create({
  card: { flexDirection: "row", gap: 12, backgroundColor: color.surface, borderRadius: radius.md, padding: 14, borderWidth: 1 },
  title: { fontFamily: font.display, fontSize: 18, color: color.text },
  row: { flexDirection: "row", gap: 12, backgroundColor: color.surface, borderRadius: radius.md, padding: 12, alignItems: "center", minHeight: 56 },
  subject: { fontFamily: font.uiBold, fontSize: 14, color: color.text },
  d: { fontFamily: font.ui, fontSize: 12, color: color.muted, lineHeight: 17 },
  pill: { borderRadius: radius.pill, paddingHorizontal: 8, paddingVertical: 3 },
  pillText: { fontFamily: font.uiBold, fontSize: 10 },
});
