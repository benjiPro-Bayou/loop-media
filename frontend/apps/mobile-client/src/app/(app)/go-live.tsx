import type { CameraType } from "expo-camera";
import * as Clipboard from "expo-clipboard";
import { router } from "expo-router";
import { useEffect, useRef, useState } from "react";
import { Pressable, ScrollView, StyleSheet, Text, TextInput, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { CameraStage } from "../../components/CameraStage";
import { Chip, Group, IconButton, Row, Tile, goBack } from "../../components/kit";
import { BattleHost } from "../../components/Battle";
import { LiveStage, liveFromPhone, type LiveHandle, type LiveState } from "../../components/LiveStage";
import { LookPanel, type LookTab } from "../../components/LookPanel";
import { Button, Icon, Notice, Screen, type IconName } from "../../components/ui";
import { useApi } from "../../lib/api";
import { config } from "../../lib/config";
import { useBattle } from "../../lib/battle";
import { setCreation, useCreation } from "../../lib/creation";
import { isNeutral } from "../../lib/look";
import { createLive, ELIGIBILITY_TEXT, endLive, useLiveEligibility, useLiveStream, type LiveSetup } from "../../lib/live";
import { usePref } from "../../lib/prefs";
import { color, font, radius } from "../../lib/theme";
import { compact } from "../../lib/videos";

// Screen G1 Go LIVE. The phone sets the stream up (ADR 0020). On Android
// and iPhone (ADR 0049) the phone streams itself (phase 2): the LIVE camera
// runs the look on the GPU and sends that picture over RTMPS, so viewers
// see what the creator sees; a dropped connection reconnects and the
// bitrate follows the network (ADR 0048). The web build, and anyone who
// prefers it, get the RTMPS server and one-time stream key for an encoder
// such as OBS (phase 1).
// The stream goes LIVE when the encoder connects, and the screen then
// shows viewers and End LIVE. Going LIVE needs a date of birth showing 18
// or older, a 30-day-old account and no active strike (OQ-L4 default);
// "Who can watch" offers followers only. LIVE moderators and gifts (coins,
// release 2) are not offered.
// "Pin products" belongs to Shop and is out of the first release.
// Enhance and Effects open the look panel (ADR 0039).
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
  const stage = useRef<LiveHandle>(null);
  const [live, setLive] = useState<{ state: LiveState; detail: string }>({ state: "starting", detail: "" });
  // Adaptive bitrate (ADR 0048): the encoder's current rate, in kbit/s.
  const [kbps, setKbps] = useState<number | null>(null);
  const [muted, setMuted] = useState(false);
  const [otherApp, setOtherApp] = useState(!liveFromPhone);
  const publish = (s: LiveSetup) => {
    setLive({ state: "connecting", detail: "" });
    // Demo build: there is no ingest server; the camera preview stays on and the LIVE goes on air.
    if (config.demo) return void setTimeout(() => setLive({ state: "live", detail: "" }), 1500);
    stage.current?.publish(s.ingest_url, s.stream_key).catch((e: unknown) => setLive({ state: "failed", detail: e instanceof Error ? e.message : String(e) }));
  };
  const tools: { n: string; i: IconName; run?: () => void; on?: boolean }[] = [
    { n: "Flip", i: "flip-camera-ios", run: () => setFacing((f) => (f === "front" ? "back" : "front")) },
    { n: "Enhance", i: "face-retouching-natural", run: () => setPanel((p) => (p === "Beauty" ? null : "Beauty")), on: !!(look.smooth || look.brighten) },
    { n: "Effects", i: "auto-awesome", run: () => setPanel((p) => (p === "Effects" ? null : "Effects")), on: !isNeutral(look) },
    liveFromPhone
      ? { n: muted ? "Muted" : "Audio", i: muted ? "mic-off" : "mic", run: () => setMuted((m) => !m), on: muted }
      : { n: "Audio", i: "mic" },
  ];
  const start = async () => {
    setBusy(true);
    setError(null);
    const r = await createLive(api, title.trim(), topic ?? "", followersOnly);
    setBusy(false);
    if (typeof r === "string") setError(r);
    else {
      setSetup(r);
      if (!otherApp) publish(r);
    }
  };
  if (setup && otherApp) return <OnAir setup={setup} onDone={() => goBack()} />;
  const overlay = (
    <>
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
            {otherApp ? (
              <View style={styles.lookNote}>
                <Notice tone="ok" title="Preview only" detail="Viewers see what your streaming app sends, so this look stays on your screen." />
              </View>
            ) : null}
            <LookPanel look={look} onChange={(l) => setCreation({ look: l })} tab={panel} onTab={setPanel} onClose={() => setPanel(null)} />
          </>
        ) : null}
    </>
  );
  return (
    <Screen style={{ backgroundColor: "#000" }}>
      {liveFromPhone ? (
        <LiveStage ref={stage} facing={facing} look={look} muted={muted} label="FRONT CAMERA PREVIEW" onStatus={(state, detail) => (state === "bitrate" ? setKbps(Number(detail) || null) : setLive({ state, detail }))}>
          {overlay}
        </LiveStage>
      ) : (
        <CameraStage facing={facing} look={look} label="FRONT CAMERA PREVIEW">
          {overlay}
        </CameraStage>
      )}
      {setup ? (
        <PhoneOnAir setup={setup} state={live} kbps={kbps} onRetry={() => publish(setup)} onStop={() => stage.current?.stop() ?? Promise.resolve()} onOtherApp={() => setOtherApp(true)} onDone={() => goBack()} />
      ) : (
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
        <Text style={styles.hint}>{otherApp ? "You’ll get a server address and stream key for OBS or another RTMPS encoder." : "Your camera goes LIVE with the look you see here."}</Text>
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
      )}
    </Screen>
  );
}

const PHONE_STATE: Partial<Record<LiveState, string>> = {
  starting: "Starting the camera…",
  previewing: "Connecting…",
  camera: "Connecting…",
  connecting: "Connecting…",
  live: "Sending your video…",
  reconnecting: "Your connection dropped. Reconnecting…",
};

/** Android, after Go LIVE: the phone streams the camera; status, viewers and End LIVE. */
function PhoneOnAir({ setup, state, kbps, onRetry, onStop, onOtherApp, onDone }: { setup: LiveSetup; state: { state: LiveState; detail: string }; kbps: number | null; onRetry: () => void; onStop: () => Promise<void>; onOtherApp: () => void; onDone: () => void }) {
  const { api } = useApi();
  const insets = useSafeAreaInsets();
  const { stream: polled, refresh } = useLiveStream(setup.stream.id, false, 3_000);
  const stream = polled ?? setup.stream;
  const [ending, setEnding] = useState(false);
  const [now, setNow] = useState(Date.now());
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(t);
  }, []);
  const end = async () => {
    setEnding(true);
    await onStop().catch(() => undefined);
    await endLive(api, stream.id);
    await refresh();
    setEnding(false);
  };
  const over = stream.status === "ended" || stream.status === "stopped";
  const failed = !over && (state.state === "failed" || state.state === "camera-error");
  const onAirFor = stream.started_at ? Math.max(0, Math.floor((now - new Date(stream.started_at).getTime()) / 1000)) : 0;
  const clock = `${Math.floor(onAirFor / 60)}:${String(onAirFor % 60).padStart(2, "0")}`;
  return (
    <View style={[styles.panel, { paddingBottom: Math.max(insets.bottom, 12) }]}>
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
      <Text style={styles.onairTitle} accessibilityRole="header" numberOfLines={2}>
        {stream.title}
      </Text>
      {!over && !failed ? (
        <Text style={styles.onairText} accessibilityLiveRegion="polite">
          {state.state === "reconnecting"
            ? `Your connection dropped. Reconnecting… viewers are waiting (${state.detail} s left).`
            : stream.status === "live"
              ? "You’re LIVE. Viewers see this picture, look included, a few seconds behind."
              : (PHONE_STATE[state.state] ?? "Connecting…")}
        </Text>
      ) : null}
      {!over && !failed && state.state === "live" && kbps !== null && kbps < 2000 ? (
        <Text style={styles.onairText} accessibilityLiveRegion="polite">
          Weak connection: sending lower quality ({(kbps / 1000).toFixed(1)} Mbit/s) so viewers keep watching.
        </Text>
      ) : null}
      {failed ? (
        <Notice title="Your video isn’t reaching Loop" detail={state.detail || "The connection to the LIVE server failed."} />
      ) : null}
      {stream.status === "live" ? <HostBattle streamId={stream.id} /> : null}
      {over ? (
        <Notice
          tone={stream.status === "ended" ? "ok" : "error"}
          title={stream.status === "ended" ? "LIVE ended" : "A moderator ended this LIVE"}
          detail={stream.status === "stopped" ? stream.stop_reason : `Peak viewers: ${compact(stream.peak_viewers)}`}
        />
      ) : null}
      {failed && stream.status === "created" ? (
        <View style={{ flexDirection: "row", gap: 10 }}>
          <Button label="Try again" icon="refresh" onPress={onRetry} style={{ flex: 1 }} />
          <Button label="Use another app" variant="secondary" onPress={onOtherApp} style={{ flex: 1 }} />
        </View>
      ) : null}
      {over ? (
        <Button label="Done" onPress={onDone} />
      ) : (
        <Button label={stream.status === "live" ? "End LIVE" : "Cancel"} variant="secondary" busy={ending} onPress={() => void end()} />
      )}
    </View>
  );
}

/** LIVE battle controls for the host (ADR 0058). */
function HostBattle({ streamId }: { streamId: string }) {
  const { battle, refresh } = useBattle(streamId, true);
  return <BattleHost streamId={streamId} battle={battle} onChange={() => void refresh()} />;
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
        {stream.status === "live" ? <HostBattle streamId={stream.id} /> : null}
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
