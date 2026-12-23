import type { Schemas, Video } from "@loop/api-client";
import * as Clipboard from "expo-clipboard";
import { router } from "expo-router";
import { useState } from "react";
import { Linking, Pressable, ScrollView, Share, StyleSheet, Text, TextInput, View } from "react-native";
import { useApi } from "../lib/api";
import { toggle, useEngagement } from "../lib/engagement";
import { creatorLabel } from "../lib/format";
import { videoLink } from "../lib/links";
import { friends, preview, reportReasons } from "../lib/preview";
import { nextPlaybackSpeed, usePlaybackSpeed } from "../lib/playback";
import { useServer } from "../lib/server";
import { color, font, radius } from "../lib/theme";
import { deleteVideo, updateVideo, useProfile } from "../lib/videos";
import { Chip, Group, Row, Sheet, Tile } from "./kit";
import { SendSheet } from "./SendSheet";
import { Avatar, Button, Icon, Notice, type IconName } from "./ui";

/** Which sheet is open over a video, if any. */
export interface VideoMenu {
  kind: "share" | "send" | "options" | "report" | "edit" | "delete";
  video: Video;
}

/** The sheets over a video: share, send to a chat, long-press options, report, and edit or
 * delete for your own (ADR 0062). One is open at a time, as iOS requires. */
export function VideoMenus({ menu, onMenu }: { menu: VideoMenu | null; onMenu: (m: VideoMenu | null) => void }) {
  const { me } = useApi();
  const { profile } = useProfile(menu?.video.creator_id, { fresh: false });
  const v = menu?.video;
  const ref: VideoRef | null = v ? { id: v.id, creator: profile?.handle ?? creatorLabel(v.creator_id), creatorId: v.creator_id, caption: v.caption, repostable: v.state === "published" && (v.audience ?? "everyone") === "everyone" && v.creator_id !== me?.id } : null;
  const show = (kind: VideoMenu["kind"]) => (menu?.kind === kind ? ref : null);
  const open = (kind: VideoMenu["kind"]) => v && onMenu({ kind, video: v });
  const close = () => onMenu(null);
  const own = v && v.creator_id === me?.id ? (open as (k: "edit" | "delete") => void) : undefined;
  return (
    <>
      <ShareSheet video={show("share")} onClose={close} onReport={() => open("report")} onSend={() => open("send")} onOwn={own} />
      <SendSheet video={show("send")} onClose={close} />
      <OptionsSheet video={show("options")} onClose={close} onReport={() => open("report")} onOwn={own} />
      <ReportSheet video={show("report")} onClose={close} />
      <Sheet visible={menu?.kind === "edit"} onClose={close} title="Edit post" height="auto">
        {v && menu?.kind === "edit" ? <EditPost key={v.id} video={v} onClose={close} onDelete={() => open("delete")} /> : null}
      </Sheet>
      <Sheet visible={menu?.kind === "delete"} onClose={close} title="Delete this video?" height="auto">
        {v && menu?.kind === "delete" ? <DeletePost key={v.id} video={v} onClose={close} /> : null}
      </Sheet>
    </>
  );
}

const WHO: [Schemas["VideoAudience"], string][] = [
  ["everyone", "Everyone"],
  ["friends", "Friends"],
  ["only_me", "Only me"],
];
const MAX_CAPTION = 2200;

function EditPost({ video, onClose, onDelete }: { video: Video; onClose: () => void; onDelete: () => void }) {
  const { api } = useApi();
  const [caption, setCaption] = useState(video.caption);
  const [audience, setAudience] = useState(video.audience ?? "everyone");
  const [comments, setComments] = useState(video.allow_comments !== false);
  const [duet, setDuet] = useState(video.allow_duet !== false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  async function save() {
    setBusy(true);
    setError(null);
    try {
      const body = caption.trim();
      // The caption goes along only when it changed: it is checked again.
      await updateVideo(api, video.id, { ...(body !== video.caption ? { caption: body } : {}), audience, allow_comments: comments, allow_duet: duet });
      onClose();
    } catch (e) {
      setError((e as Error).message);
      setBusy(false);
    }
  }
  return (
    <ScrollView contentContainerStyle={styles.form} keyboardShouldPersistTaps="handled">
      {error ? <Notice title="Not saved" detail={error} /> : null}
      <TextInput
        style={styles.caption}
        multiline
        maxLength={MAX_CAPTION}
        value={caption}
        onChangeText={setCaption}
        placeholder="Describe your video. Add #hashtags."
        placeholderTextColor={color.muted}
        accessibilityLabel="Caption"
      />
      <Text style={styles.formLabel}>Who can watch</Text>
      <View style={styles.chips}>
        {WHO.map(([value, label]) => (
          <Chip key={value} label={label} selected={audience === value} onPress={() => setAudience(value)} />
        ))}
      </View>
      <Group>
        <Row icon="chat" label="Allow comments" toggle={{ value: comments, onChange: setComments }} />
        <Row icon="view-column" label="Allow Duet and Stitch" toggle={{ value: duet, onChange: setDuet }} last />
      </Group>
      <Button label="Save" onPress={() => void save()} busy={busy} disabled={busy} />
      <Row icon="delete-outline" label="Delete video" tint={color.live} onPress={onDelete} chevron={false} last />
    </ScrollView>
  );
}

function DeletePost({ video, onClose }: { video: Video; onClose: () => void }) {
  const { api } = useApi();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  function run() {
    setBusy(true);
    setError(null);
    deleteVideo(api, video.id)
      .then(onClose)
      .catch((e: Error) => {
        setError(e.message);
        setBusy(false);
      });
  }
  return (
    <View style={styles.form}>
      {error ? <Notice title="Not deleted" detail={error} /> : null}
      <Text style={styles.formText}>It disappears for everyone right away, with its comments and likes. You can’t undo this.</Text>
      <Button label="Delete video" icon="delete-outline" onPress={run} busy={busy} disabled={busy} />
      <Button label="Keep it" variant="secondary" onPress={onClose} />
    </View>
  );
}

type OwnAction = (kind: "edit" | "delete") => void;

interface VideoRef {
  id: string;
  creator: string;
  creatorId?: string;
  caption: string;
  /** Someone else's public video. */
  repostable: boolean;
}

// Screen 06 Share. Message picks who gets the video (test builds also show
// sample friends). Copy link, SMS and More use the phone's own sharing.
function ShareSheet({ video, onClose, onReport, onSend, onOwn }: { video: VideoRef | null; onClose: () => void; onReport: () => void; onSend: () => void; onOwn?: OwnAction }) {
  const { server } = useServer();
  const eng = useEngagement();
  const [copied, setCopied] = useState(false);
  if (!video) return <Sheet visible={false} onClose={onClose}>{null}</Sheet>;
  const reposted = eng.has("repost", video.id);
  const link = videoLink(server.origin, video.id);
  const apps: { n: string; i: IconName; bg: string; fg: string; run: () => void }[] = [
    { n: copied ? "Copied" : "Copy link", i: copied ? "check" : "link", bg: color.text, fg: color.onAccent, run: () => void Clipboard.setStringAsync(link).then(() => setCopied(true)) },
    { n: "Message", i: "send", bg: color.accent, fg: color.onAccent, run: onSend },
    ...(video.repostable || reposted ? [{ n: reposted ? "Undo repost" : "Repost", i: "repeat" as const, bg: "#f2c14e", fg: color.onAccent, run: () => { void toggle("repost", video.id); onClose(); } }] : []),
    { n: "SMS", i: "sms", bg: "#6fd0a8", fg: color.onAccent, run: () => void Linking.openURL(`sms:?body=${encodeURIComponent(link)}`).catch(() => undefined) },
    { n: "More", i: "more-horiz", bg: "#252321", fg: color.text, run: () => void Share.share({ message: link, url: link }).catch(() => undefined) },
  ];
  const actions: { n: string; i: IconName; run: () => void }[] = [
    { n: "Save video", i: "download", run: () => void toggle("save", video.id, true) },
    { n: "Duet", i: "view-column", run: () => { onClose(); router.push({ pathname: "/duet", params: { video: video.id, creator: video.creator } }); } },
    { n: "Stitch", i: "content-cut", run: () => { onClose(); router.push({ pathname: "/duet", params: { video: video.id, creator: video.creator, mode: "Stitch" } }); } },
    ...(onOwn
      ? ([
          { n: "Edit", i: "edit", run: () => onOwn("edit") },
          { n: "Delete", i: "delete-outline", run: () => onOwn("delete") },
        ] as const)
      : ([
          { n: "Not interested", i: "heart-broken", run: () => { void toggle("hide", video.id, true); onClose(); } },
          { n: "Report", i: "flag", run: onReport },
        ] as const)),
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
function OptionsSheet({ video, onClose, onReport, onOwn }: { video: VideoRef | null; onClose: () => void; onReport: () => void; onOwn?: OwnAction }) {
  const speed = usePlaybackSpeed();
  if (!video) return <Sheet visible={false} onClose={onClose}>{null}</Sheet>;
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
          <Row icon="speed" label="Playback speed" value={`${speed}×`} onPress={nextPlaybackSpeed} chevron={false} last={!!onOwn} />
          {onOwn ? null : <Row icon="heart-broken" label="Not interested" onPress={() => { void toggle("hide", video.id, true); onClose(); }} chevron={false} last />}
        </Group>
        {onOwn ? (
          <Group>
            <Row icon="edit" label="Edit post" onPress={() => onOwn("edit")} />
            <Row icon="delete-outline" label="Delete video" tint={color.live} onPress={() => onOwn("delete")} last />
          </Group>
        ) : (
        <Pressable onPress={onReport} accessibilityRole="button" accessibilityLabel="Report" style={styles.reportBtn}>
          <Icon name="outlined-flag" size={20} tint={color.live} />
          <Text style={styles.reportText}>Report</Text>
          <Icon name="chevron-right" size={20} tint={color.live} />
        </Pressable>
        )}
      </View>
    </Sheet>
  );
}

// Screen R2: pick a reason. The details step (R3) is its own screen.
function ReportSheet({ video, onClose }: { video: VideoRef | null; onClose: () => void }) {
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
  form: { paddingHorizontal: 16, paddingBottom: 8, gap: 14 },
  formLabel: { fontFamily: font.uiBold, fontSize: 13, color: color.text2 },
  formText: { fontFamily: font.ui, fontSize: 14, lineHeight: 20, color: color.text2 },
  caption: { minHeight: 96, maxHeight: 180, backgroundColor: color.surface3, borderRadius: radius.md, padding: 12, color: color.text, fontFamily: font.ui, fontSize: 15, textAlignVertical: "top" },
  chips: { flexDirection: "row", gap: 8 },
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
