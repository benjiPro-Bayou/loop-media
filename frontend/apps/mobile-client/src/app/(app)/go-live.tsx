import type { CameraType } from "expo-camera";
import * as Clipboard from "expo-clipboard";
import { router } from "expo-router";
import { useEffect, useState } from "react";
import { Pressable, ScrollView, StyleSheet, Text, TextInput, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { CameraStage } from "../../components/CameraStage";
import { Chip, Group, IconButton, Row, Tile, goBack } from "../../components/kit";
import { LookPanel, type LookTab } from "../../components/LookPanel";
import { Button, Icon, Notice, Screen, type IconName } from "../../components/ui";
import { useApi } from "../../lib/api";
import { setCreation, useCreation } from "../../lib/creation";
import { isNeutral } from "../../lib/look";
import { createLive, ELIGIBILITY_TEXT, endLive, useLiveEligibility, useLiveStream, type LiveSetup } from "../../lib/live";
import { usePref } from "../../lib/prefs";
import { color, font, radius } from "../../lib/theme";
import { compact } from "../../lib/videos";

// Screen G1 Go LIVE. Phase 1 (ADR 0020): the phone sets the stream up and
// shows the RTMPS server and one-time stream key for an encoder such as OBS;
// publishing straight from the phone camera needs a native encoder module
// and comes later. The stream goes LIVE when the encoder connects, and this
// screen then shows viewers and End LIVE. Going LIVE needs a date of birth
// showing 18 or older, a 30-day-old account and no active strike (OQ-L4
// default); "Who can watch" offers followers only. LIVE moderators and
// gifts (coins, release 2) are not offered.
// "Pin products" belongs to Shop and is out of the first release.
// Enhance and Effects open the look panel (ADR 0039): the preview shows it
// live. Viewers see what the encoder sends, so the look reaches the stream
// once the phone itself publishes (phase 2); the panel says so.
const TOPICS = ["DIY", "Cooking", "Gaming", "Music", "Chat", "Fitness"];

export default function GoLive() {
  const { api } = useApi();
  const insets = useSafeAreaInsets();
  const [facing, setFacing] = useState<CameraType>("front");
  const { look } = useCreation();
  const [panel, setPanel] = useState<LookTab | null>(null);
  const [title, setTitle] = useState("");
  const [topic, setTopic] = usePref<string | null>("live.topic", null);
  const [setup, setSetup] = useState<LiveSetup | null>(null);
  const [followersOnly, setFollowersOnly] = usePref<boolean>("live.followersOnly", false);
  const eligibility = useLiveEligibility();
  const blocked = eligibility && !eligibility.eligible ? eligibility.reasons : null;
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const tools: { n: string; i: IconName; run?: () => void; on?: boolean }[] = [
    { n: "Flip", i: "flip-camera-ios", run: () => setFacing((f) => (f === "front" ? "back" : "front")) },
    { n: "Enhance", i: "face-retouching-natural", run: () => setPanel((p) => (p === "Beauty" ? null : "Beauty")), on: !!(look.smooth || look.brighten) },
    { n: "Effects", i: "auto-awesome", run: () => setPanel((p) => (p === "Effects" ? null : "Effects")), on: !isNeutral(look) },
    { n: "Audio", i: "mic" },
  ];
  const start = async () => {
    setBusy(true);
    setError(null);
    const r = await createLive(api, title.trim(), topic ?? "", followersOnly);
    setBusy(false);
    if (typeof r === "string") setError(r);
    else setSetup(r);
  };
  if (setup) return <OnAir setup={setup} onDone={() => goBack()} />;
  return (
    <Screen style={{ backgroundColor: "#000" }}>
      <CameraStage facing={facing} look={look} label="FRONT CAMERA PREVIEW">
        <View style={[styles.top, { paddingTop: insets.top + 6 }]}>
          <IconButton icon="close" label="Close" onPress={() => goBack()} />
          <IconButton icon="settings" label="LIVE settings" onPress={() => router.push("/settings/privacy")} />
        </View>
        <View style={[styles.tools, { top: insets.top + 60 }]}>
          {tools.map((t) => (
            <Pressable key={t.n} onPress={t.run} accessibilityRole="button" accessibilityLabel={t.n} style={styles.tool}>
              <Icon name={t.i} size={24} tint={t.on ? color.accent : color.text} />
              <Text style={styles.toolText}>{t.n}</Text>
            </Pressable>
          ))}
        </View>
        {panel ? (
          <>
            <View style={styles.lookNote}>
              <Notice tone="ok" title="Preview only for now" detail="Viewers see what your streaming app sends. The look reaches viewers once LIVE streams straight from the phone." />
            </View>
            <LookPanel look={look} onChange={(l) => setCreation({ look: l })} tab={panel} onTab={setPanel} onClose={() => setPanel(null)} />
          </>
        ) : null}
      </CameraStage>
      <View style={styles.panel}>
        <View style={styles.head}>
          <Tile style={styles.cover} a11y="Change cover">
            <Text style={styles.change}>Change</Text>
          </Tile>
          <View style={{ flex: 1, gap: 8 }}>
            <TextInput style={styles.title} value={title} onChangeText={setTitle} placeholder="Add a title" placeholderTextColor={color.muted} accessibilityLabel="LIVE title" maxLength={100} />
            <View style={{ flexDirection: "row", gap: 6 }}>
              {topic ? <Chip label={topic} onPress={() => setTopic(null)} /> : null}
              <Chip label="Topic" icon="add" onPress={() => setTopic(TOPICS[(TOPICS.indexOf(topic ?? "") + 1) % TOPICS.length]!)} />
            </View>
          </View>
        </View>
        <Group>
          <Row
            icon={followersOnly ? "group" : "public"}
            label="Followers only"
            sub={followersOnly ? "Only your followers can watch" : "Everyone can watch"}
            toggle={{ value: followersOnly, onChange: setFollowersOnly }}
          />
          <Row icon="filter-alt" label="Comment filter" onPress={() => router.push("/settings/content")} last />
        </Group>
        {blocked ? <Notice title="You can’t go LIVE yet" detail={blocked.map((r) => ELIGIBILITY_TEXT[r]).join(" ")} /> : null}
        {error ? <Notice title="Couldn’t start LIVE" detail={error} /> : null}
        <Button label="Go LIVE" icon="sensors" busy={busy} disabled={!title.trim() || !!blocked} onPress={() => void start()} style={{ backgroundColor: color.live }} />
        <Text style={styles.hint}>You’ll get a server address and stream key for OBS or another RTMPS encoder.</Text>
        <View style={[styles.modes, { paddingBottom: Math.max(insets.bottom, 6) }]}>
          <Pressable onPress={() => router.replace("/post")} accessibilityRole="button" accessibilityLabel="Post" hitSlop={8}>
            <Text style={styles.mode}>POST</Text>
          </Pressable>
          <Pressable onPress={() => router.replace("/camera")} accessibilityRole="button" accessibilityLabel="Create" hitSlop={8}>
            <Text style={styles.mode}>CREATE</Text>
          </Pressable>
          <Text style={[styles.mode, { color: color.text }]}>LIVE</Text>
        </View>
      </View>
    </Screen>
  );
}

/** After Go LIVE: encoder settings until it connects, then the LIVE status and End LIVE. */
function OnAir({ setup, onDone }: { setup: LiveSetup; onDone: () => void }) {
  const { api } = useApi();
  const insets = useSafeAreaInsets();
  const { stream: polled, refresh } = useLiveStream(setup.stream.id, false, 3_000);
  const stream = polled ?? setup.stream;
  const [ending, setEnding] = useState(false);
  const [copied, setCopied] = useState<string | null>(null);
  const [now, setNow] = useState(Date.now());
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(t);
  }, []);
  const copy = async (what: string, value: string) => {
    await Clipboard.setStringAsync(value);
    setCopied(what);
  };
  const end = async () => {
    setEnding(true);
    await endLive(api, stream.id);
    await refresh();
    setEnding(false);
  };
  const over = stream.status === "ended" || stream.status === "stopped";
  const onAirFor = stream.started_at ? Math.max(0, Math.floor((now - new Date(stream.started_at).getTime()) / 1000)) : 0;
  const clock = `${Math.floor(onAirFor / 60)}:${String(onAirFor % 60).padStart(2, "0")}`;
  return (
    <Screen>
      <ScrollView contentContainerStyle={[styles.onair, { paddingTop: insets.top + 12, paddingBottom: Math.max(insets.bottom, 16) }]}>
        <View style={styles.onairTop}>
          <IconButton icon="close" label="Close" onPress={onDone} />
        </View>
        {stream.status === "live" ? (
          <View style={styles.badgeRow} accessibilityLiveRegion="polite">
            <View style={styles.liveBadge}>
              <Text style={styles.liveBadgeText}>LIVE</Text>
            </View>
            <Text style={styles.stat}>{clock}</Text>
            <View style={styles.viewers}>
              <Icon name="visibility" size={16} />
              <Text style={styles.stat}>{compact(stream.viewers)}</Text>
            </View>
          </View>
        ) : null}
        <Text style={styles.onairTitle} accessibilityRole="header">
          {stream.title}
        </Text>
        {stream.status === "created" ? (
          <>
            <Text style={styles.onairText} accessibilityLiveRegion="polite">
              Waiting for your encoder… Enter these in OBS (Settings, Stream, Custom) or any RTMPS encoder, then start streaming.
            </Text>
            <Field label="Server" value={setup.ingest_url} onCopy={() => void copy("Server", setup.ingest_url)} />
            <Field label="Stream key" value={setup.stream_key} secret onCopy={() => void copy("Stream key", setup.stream_key)} />
            {copied ? <Text style={styles.copied}>{copied} copied</Text> : null}
            <Text style={styles.hint}>The key works for this stream only. Keep it private: anyone with it can stream as you.</Text>
          </>
        ) : null}
        {stream.status === "live" ? <Text style={styles.onairText}>You’re LIVE. Viewers see your encoder’s video with a few seconds’ delay.</Text> : null}
        {over ? (
          <Notice
            tone={stream.status === "ended" ? "ok" : "error"}
            title={stream.status === "ended" ? "LIVE ended" : "A moderator ended this LIVE"}
            detail={stream.status === "stopped" ? stream.stop_reason : `Peak viewers: ${compact(stream.peak_viewers)}`}
          />
        ) : null}
        <View style={{ flex: 1 }} />
        {over ? (
          <Button label="Done" onPress={onDone} />
        ) : (
          <Button label={stream.status === "live" ? "End LIVE" : "Cancel"} variant="secondary" busy={ending} onPress={() => void end()} />
        )}
      </ScrollView>
    </Screen>
  );
}

function Field({ label, value, secret, onCopy }: { label: string; value: string; secret?: boolean; onCopy: () => void }) {
  const [shown, setShown] = useState(!secret);
  return (
    <View style={styles.field}>
      <View style={{ flex: 1 }}>
        <Text style={styles.fieldLabel}>{label}</Text>
        <Text style={styles.fieldValue} selectable numberOfLines={2}>
          {shown ? value : "•".repeat(24)}
        </Text>
      </View>
      {secret ? <IconButton icon={shown ? "visibility-off" : "visibility"} label={shown ? `Hide ${label.toLowerCase()}` : `Show ${label.toLowerCase()}`} onPress={() => setShown((s) => !s)} /> : null}
      <IconButton icon="content-copy" label={`Copy ${label.toLowerCase()}`} onPress={onCopy} />
    </View>
  );
}

const styles = StyleSheet.create({
  lookNote: { position: "absolute", left: 12, right: 12, top: "30%" },
  top: { position: "absolute", left: 0, right: 0, top: 0, flexDirection: "row", justifyContent: "space-between", paddingHorizontal: 10 },
  tools: { position: "absolute", right: 10, gap: 12, alignItems: "center" },
  tool: { alignItems: "center", gap: 2, minWidth: 48, minHeight: 44 },
  toolText: { fontFamily: font.uiMedium, fontSize: 10, color: color.text },
  panel: { backgroundColor: color.surface, borderTopLeftRadius: 18, borderTopRightRadius: 18, padding: 12, gap: 10, marginTop: -18 },
  head: { flexDirection: "row", gap: 12, alignItems: "center" },
  cover: { width: 64, height: 80, borderRadius: radius.sm },
  change: { fontFamily: font.uiBold, fontSize: 10, color: color.text, backgroundColor: "rgba(15,14,13,0.7)", textAlign: "center", paddingVertical: 3 },
  title: { fontFamily: font.uiBold, fontSize: 15, color: color.text, minHeight: 36 },
  hint: { fontFamily: font.ui, fontSize: 12, color: color.muted, textAlign: "center" },
  modes: { flexDirection: "row", justifyContent: "center", gap: 22, paddingTop: 4 },
  mode: { fontFamily: font.uiBold, fontSize: 12, color: color.muted, letterSpacing: 0.5 },
  onair: { flexGrow: 1, paddingHorizontal: 16, gap: 14 },
  onairTop: { flexDirection: "row", justifyContent: "flex-end", marginRight: -6 },
  badgeRow: { flexDirection: "row", alignItems: "center", gap: 10 },
  liveBadge: { backgroundColor: color.live, borderRadius: 4, paddingHorizontal: 8, paddingVertical: 3 },
  liveBadgeText: { fontFamily: font.uiBold, fontSize: 12, color: color.onAccent, letterSpacing: 0.6 },
  viewers: { flexDirection: "row", alignItems: "center", gap: 4 },
  stat: { fontFamily: font.uiBold, fontSize: 14, color: color.text },
  onairTitle: { fontFamily: font.display, fontSize: 24, color: color.text },
  onairText: { fontFamily: font.ui, fontSize: 14, color: color.text2, lineHeight: 20 },
  field: { flexDirection: "row", alignItems: "center", gap: 4, backgroundColor: color.surface2, borderRadius: radius.md, paddingLeft: 14, paddingVertical: 8 },
  fieldLabel: { fontFamily: font.uiBold, fontSize: 12, color: color.muted },
  fieldValue: { fontFamily: font.uiMedium, fontSize: 14, color: color.text },
  copied: { fontFamily: font.uiMedium, fontSize: 12, color: color.accent },
});
