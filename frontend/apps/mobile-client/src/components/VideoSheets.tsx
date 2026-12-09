import * as Clipboard from "expo-clipboard";
import { router } from "expo-router";
import { useState } from "react";
import { Linking, Pressable, ScrollView, Share, StyleSheet, Text, View } from "react-native";
import { toggle } from "../lib/engagement";
import { videoLink } from "../lib/links";
import { friends, preview, reportReasons } from "../lib/preview";
import { useServer } from "../lib/server";
import { color, font, radius } from "../lib/theme";
import { Group, Row, Sheet, Tile } from "./kit";
import { Avatar, Icon, type IconName } from "./ui";

export interface VideoRef {
  id: string;
  creator: string;
  creatorId?: string;
  caption: string;
}

// Screen 06 Share. Friends appear once messaging exists (test builds show
// sample friends). Copy link, SMS and More use the phone's own sharing.
export function ShareSheet({ video, onClose, onReport }: { video: VideoRef | null; onClose: () => void; onReport: () => void }) {
  const { server } = useServer();
  const [copied, setCopied] = useState(false);
  if (!video) return <Sheet visible={false} onClose={onClose}>{null}</Sheet>;
  const link = videoLink(server.origin, video.id);
  const apps: { n: string; i: IconName; bg: string; fg: string; run: () => void }[] = [
    { n: copied ? "Copied" : "Copy link", i: copied ? "check" : "link", bg: color.text, fg: color.onAccent, run: () => void Clipboard.setStringAsync(link).then(() => setCopied(true)) },
    { n: "Message", i: "send", bg: color.accent, fg: color.onAccent, run: () => { onClose(); router.push("/inbox"); } },
    { n: "Story", i: "add-circle", bg: color.live, fg: color.onAccent, run: () => { onClose(); router.push("/camera"); } },
    { n: "SMS", i: "sms", bg: "#6fd0a8", fg: color.onAccent, run: () => void Linking.openURL(`sms:?body=${encodeURIComponent(link)}`).catch(() => undefined) },
    { n: "More", i: "more-horiz", bg: "#252321", fg: color.text, run: () => void Share.share({ message: link, url: link }).catch(() => undefined) },
  ];
  const actions: { n: string; i: IconName; run: () => void }[] = [
    { n: "Save video", i: "download", run: () => void toggle("save", video.id, true) },
    { n: "Duet", i: "view-column", run: () => { onClose(); router.push({ pathname: "/duet", params: { video: video.id, creator: video.creator } }); } },
    { n: "Stitch", i: "content-cut", run: () => { onClose(); router.push({ pathname: "/duet", params: { video: video.id, creator: video.creator, mode: "Stitch" } }); } },
    { n: "Not interested", i: "heart-broken", run: () => { void toggle("hide", video.id, true); onClose(); } },
    { n: "Report", i: "flag", run: onReport },
  ];
  return (
    <Sheet visible onClose={onClose} title="Share to" height="auto">
      {preview ? <Strip items={friends.map((n) => ({ n, node: <Avatar name={n} size={52} />, run: () => { onClose(); router.push("/inbox"); } }))} /> : null}
      <Strip items={apps.map((a) => ({ n: a.n, node: <Circle icon={a.i} bg={a.bg} fg={a.fg} />, run: a.run }))} />
      <Strip items={actions.map((a) => ({ n: a.n, node: <Circle icon={a.i} bg="#252321" fg={color.text} />, run: a.run }))} last />
    </Sheet>
  );
}

function Circle({ icon, bg, fg }: { icon: IconName; bg: string; fg: string }) {
  return (
    <View style={[styles.circle, { backgroundColor: bg }]}>
      <Icon name={icon} size={24} tint={fg} />
    </View>
  );
}

function Strip({ items, last }: { items: { n: string; node: React.ReactNode; run: () => void }[]; last?: boolean }) {
  return (
    <ScrollView horizontal showsHorizontalScrollIndicator={false} style={[styles.strip, !last && styles.stripLine]} contentContainerStyle={{ gap: 14, paddingHorizontal: 16 }}>
      {items.map((it) => (
        <Pressable key={it.n} onPress={it.run} accessibilityRole="button" accessibilityLabel={it.n} style={styles.stripItem}>
          {it.node}
          <Text style={styles.stripText} numberOfLines={1}>
            {it.n}
          </Text>
        </Pressable>
      ))}
    </ScrollView>
  );
}

// Screen R1: long-press options.
export function OptionsSheet({ video, onClose, onReport }: { video: VideoRef | null; onClose: () => void; onReport: () => void }) {
  const [speed, setSpeed] = useState(1);
  const [captions, setCaptions] = useState(false);
  if (!video) return <Sheet visible={false} onClose={onClose}>{null}</Sheet>;
  const speeds = [0.5, 1, 1.5, 2];
  return (
    <Sheet visible onClose={onClose} height="auto">
      <View style={styles.optHead}>
        <Tile style={styles.optThumb} a11y="Video cover" />
        <View style={{ flex: 1 }}>
          <Text style={styles.optName}>{video.creator}</Text>
          <Text style={styles.optCap} numberOfLines={1}>
            {video.caption}
          </Text>
        </View>
      </View>
      <View style={{ paddingHorizontal: 16, gap: 12, paddingBottom: 8 }}>
        <Group>
          <Row icon="download" label="Save video" onPress={() => { void toggle("save", video.id, true); onClose(); }} chevron={false} />
          <Row icon="speed" label="Playback speed" value={`${speed}×`} onPress={() => setSpeed(speeds[(speeds.indexOf(speed) + 1) % speeds.length]!)} chevron={false} />
          <Row icon="closed-caption" label="Captions" toggle={{ value: captions, onChange: setCaptions }} />
          <Row icon="heart-broken" label="Not interested" onPress={() => { void toggle("hide", video.id, true); onClose(); }} chevron={false} last />
        </Group>
        <Pressable onPress={onReport} accessibilityRole="button" accessibilityLabel="Report" style={styles.reportBtn}>
          <Icon name="outlined-flag" size={20} tint={color.live} />
          <Text style={styles.reportText}>Report</Text>
          <Icon name="chevron-right" size={20} tint={color.live} />
        </Pressable>
      </View>
    </Sheet>
  );
}

// Screen R2: pick a reason. The details step (R3) is its own screen.
export function ReportSheet({ video, onClose }: { video: VideoRef | null; onClose: () => void }) {
  if (!video) return <Sheet visible={false} onClose={onClose}>{null}</Sheet>;
  return (
    <Sheet visible onClose={onClose} title="Report" height="80%">
      <Text style={styles.reportNote}>Reports are anonymous. The creator won’t know who reported them.</Text>
      <ScrollView contentContainerStyle={{ paddingHorizontal: 8, paddingBottom: 12 }}>
        {reportReasons.map(([n, i]) => (
          <Pressable
            key={n}
            onPress={() => {
              onClose();
              router.push({ pathname: "/report", params: { video: video.id, creator: video.creator, ...(video.creatorId ? { creatorId: video.creatorId } : {}), reason: n } });
            }}
            accessibilityRole="button"
            accessibilityLabel={n}
            style={({ pressed }) => [styles.reason, pressed && { backgroundColor: "#252321" }]}
          >
            <Icon name={i} size={22} tint={color.text2} />
            <Text style={styles.reasonText}>{n}</Text>
            <Icon name="chevron-right" size={20} tint={color.muted2} />
          </Pressable>
        ))}
      </ScrollView>
    </Sheet>
  );
}

const styles = StyleSheet.create({
  circle: { width: 52, height: 52, borderRadius: 26, alignItems: "center", justifyContent: "center" },
  strip: { flexGrow: 0, paddingVertical: 14 },
  stripLine: { borderBottomWidth: StyleSheet.hairlineWidth, borderBottomColor: color.line2 },
  stripItem: { alignItems: "center", gap: 6, width: 64 },
  stripText: { fontFamily: font.ui, fontSize: 11, color: color.text2 },
  optHead: { flexDirection: "row", gap: 12, alignItems: "center", padding: 16 },
  optThumb: { width: 40, height: 52, borderRadius: radius.sm },
  optName: { fontFamily: font.uiBold, fontSize: 13, color: color.text },
  optCap: { fontFamily: font.ui, fontSize: 12, color: color.muted },
  reportBtn: { flexDirection: "row", alignItems: "center", gap: 12, minHeight: 52, borderRadius: radius.md, borderWidth: 1.5, borderColor: color.live, paddingHorizontal: 14 },
  reportText: { flex: 1, fontFamily: font.uiBold, fontSize: 14, color: color.live },
  reportNote: { fontFamily: font.ui, fontSize: 12, color: color.muted, textAlign: "center", paddingHorizontal: 32, marginBottom: 8 },
  reason: { flexDirection: "row", alignItems: "center", gap: 14, paddingHorizontal: 12, minHeight: 52, borderRadius: radius.md },
  reasonText: { flex: 1, fontFamily: font.uiMedium, fontSize: 14, color: color.text },
});
