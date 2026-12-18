import { useEffect, useState } from "react";
import { Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { BATTLE_LENGTHS, clock, secondsLeft, sides, useBattleActions, type Battle } from "../lib/battle";
import { useLiveStreams } from "../lib/live";
import { color, font, radius } from "../lib/theme";
import { useProfile } from "../lib/videos";
import { SmallButton } from "./kit";
import { Notice } from "./ui";

// LIVE battle pieces (ADR 0058): the score bar everyone sees, and the
// host's panel to invite, answer and follow a battle.

const OURS = color.live;
const THEIRS = "#4f8cff";

function useNow(on: boolean): number {
  const [now, setNow] = useState(Date.now());
  useEffect(() => {
    if (!on) return;
    const t = setInterval(() => setNow(Date.now()), 500);
    return () => clearInterval(t);
  }, [on]);
  return now;
}

/** Scores, time left, and the result once it ends. */
export function BattleBar({ battle, streamId }: { battle: Battle; streamId: string }) {
  const { mine, theirs, won } = sides(battle, streamId);
  const running = battle.status === "active";
  const now = useNow(running);
  const { profile } = useProfile(theirs.host_id, { fresh: false });
  const total = mine.score + theirs.score;
  const share = total === 0 ? 0.5 : mine.score / total;
  const result =
    battle.status === "ended" ? (won === null ? "It’s a draw" : won ? "This host won the battle" : `@${profile?.handle ?? "opponent"} won the battle`) : null;
  return (
    <View style={styles.bar} accessibilityRole="summary" accessibilityLabel={`Battle: ${mine.score} to ${theirs.score}${running ? `, ${secondsLeft(battle, now)} seconds left` : ""}`}>
      <View style={styles.track}>
        <View style={{ flex: Math.max(share, 0.02), backgroundColor: OURS }} />
        <View style={{ flex: Math.max(1 - share, 0.02), backgroundColor: THEIRS }} />
      </View>
      <View style={styles.row}>
        <Text style={styles.score}>{mine.score.toLocaleString()}</Text>
        <Text style={styles.center}>{running ? `BATTLE ${clock(secondsLeft(battle, now))}` : (result ?? "BATTLE")}</Text>
        <Text style={styles.score}>{theirs.score.toLocaleString()}</Text>
      </View>
    </View>
  );
}

/** The host's battle controls on the on-air screen. */
export function BattleHost({ streamId, battle, onChange }: { streamId: string; battle: Battle | null; onChange: () => void }) {
  const { invite, answer } = useBattleActions();
  const [picking, setPicking] = useState(false);
  const [length, setLength] = useState<(typeof BATTLE_LENGTHS)[number]>(300);
  const [error, setError] = useState<string | null>(null);
  const { items } = useLiveStreams(picking);
  const others = items.filter((s) => s.id !== streamId && !s.followers_only);
  const act = async (p: Promise<string | null>) => {
    setError(await p);
    setPicking(false);
    onChange();
  };
  const invitedMe = battle?.status === "invited" && battle.invitee.stream_id === streamId;
  const waiting = battle?.status === "invited" && battle.inviter.stream_id === streamId;
  const other = battle ? sides(battle, streamId).theirs.host_id : undefined;
  const { profile } = useProfile(other, { fresh: false });
  const who = profile?.handle ? `@${profile.handle}` : "Another host";
  return (
    <View style={{ gap: 8 }}>
      {battle && (battle.status === "active" || battle.status === "ended") ? <BattleBar battle={battle} streamId={streamId} /> : null}
      {invitedMe ? (
        <View style={styles.card}>
          <Text style={styles.cardText}>{who} invites you to a {Math.round(battle.duration_s / 60)}-minute battle</Text>
          <View style={styles.row}>
            <SmallButton label="Accept" tone="accent" onPress={() => void act(answer(battle.id, "accept"))} />
            <SmallButton label="Decline" onPress={() => void act(answer(battle.id, "decline"))} />
          </View>
        </View>
      ) : null}
      {waiting ? (
        <View style={styles.card}>
          <Text style={styles.cardText}>Waiting for {who} to accept…</Text>
          <SmallButton label="Cancel" onPress={() => void act(answer(battle.id, "cancel"))} />
        </View>
      ) : null}
      {!battle || battle.status === "ended" ? (
        picking ? (
          <View style={styles.card}>
            <View style={styles.row}>
              {BATTLE_LENGTHS.map((l) => (
                <Pressable key={l} onPress={() => setLength(l)} accessibilityRole="radio" aria-checked={length === l} style={[styles.chip, length === l && styles.chipOn]}>
                  <Text style={[styles.chipText, length === l && { color: color.onAccent }]}>{l / 60} min</Text>
                </Pressable>
              ))}
            </View>
            {others.length === 0 ? <Text style={styles.cardText}>No other host is LIVE right now.</Text> : null}
            <ScrollView style={{ maxHeight: 180 }}>
              {others.map((s) => (
                <Pressable key={s.id} style={styles.pick} onPress={() => void act(invite(streamId, s.id, length))} accessibilityRole="button" accessibilityLabel={`Invite ${s.title}`}>
                  <Text style={styles.cardText} numberOfLines={1}>{s.title}</Text>
                  <Text style={styles.sub}>{s.viewers} watching</Text>
                </Pressable>
              ))}
            </ScrollView>
            <SmallButton label="Close" onPress={() => setPicking(false)} />
          </View>
        ) : (
          <SmallButton label="Start a battle" icon="sports-mma" tone="light" onPress={() => setPicking(true)} />
        )
      ) : null}
      {error ? <Notice title={error} /> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  bar: { gap: 4 },
  track: { flexDirection: "row", height: 8, borderRadius: radius.pill, overflow: "hidden" },
  row: { flexDirection: "row", alignItems: "center", justifyContent: "space-between", gap: 8 },
  score: { fontFamily: font.uiBold, fontSize: 13, color: color.text },
  center: { fontFamily: font.uiBold, fontSize: 12, color: color.text, letterSpacing: 0.5 },
  card: { backgroundColor: "rgba(15,14,13,0.8)", borderRadius: radius.md, padding: 12, gap: 8 },
  cardText: { fontFamily: font.uiMedium, fontSize: 13, color: color.text },
  sub: { fontFamily: font.ui, fontSize: 11, color: color.muted },
  chip: { paddingHorizontal: 12, minHeight: 32, borderRadius: radius.pill, backgroundColor: color.surface3, justifyContent: "center" },
  chipOn: { backgroundColor: color.accent },
  chipText: { fontFamily: font.uiBold, fontSize: 12, color: color.text },
  pick: { paddingVertical: 8, borderBottomWidth: StyleSheet.hairlineWidth, borderBottomColor: color.line2 },
});
