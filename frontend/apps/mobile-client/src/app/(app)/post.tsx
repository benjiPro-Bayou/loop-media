import { unwrap, type Schemas } from "@loop/api-client";
import * as Crypto from "expo-crypto";
import * as ImagePicker from "expo-image-picker";
import { router } from "expo-router";
import { useEffect, useState } from "react";
import { Pressable, ScrollView, StyleSheet, Text, TextInput, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { CoverPicker } from "../../components/CoverPicker";
import { Chip, Group, Row } from "../../components/kit";
import { Button, Icon, Notice, Screen } from "../../components/ui";
import { useApi } from "../../lib/api";
import { config } from "../../lib/config";
import { setCreation, useCreation } from "../../lib/creation";
import { attachDemoUpload } from "../../lib/demo/server";
import { describeEdit, editForUpload } from "../../lib/edit";
import { describeLook, lookForUpload } from "../../lib/look";
import { usePref } from "../../lib/prefs";
import { color, font, radius } from "../../lib/theme";

// Screen 12 Post composer. The video goes straight to object storage on a
// presigned URL; the API never sees the bytes. A clip recorded in Create
// arrives through the creation store; Upload picks one from the gallery.
// Who can watch, comments, Duet & Stitch, location, the cover frame and a
// scheduled time go with the upload and are stored per video (ADR 0045);
// the first three are also remembered here as posting defaults. Drafts are
// kept on this device. The camera look (filters, beauty,
// effects; ADR 0039) goes with the upload and the server bakes it in;
// "Filters & effects" opens Edit to change it, for gallery videos too.
type ContentType = Schemas["StartUploadRequest"]["content_type"];
const ACCEPTED: ContentType[] = ["video/mp4", "video/quicktime", "video/webm", "image/jpeg", "image/png", "text/plain"];
const MAX_CAPTION = 2200;

interface Picked {
  uri: string;
  name: string;
  type: string;
  size: number;
  file?: Blob;
}
type Phase = { kind: "idle" } | { kind: "uploading"; pct: number } | { kind: "done" } | { kind: "error"; message: string };

function putWithProgress(url: string, body: Blob, headers: Record<string, string>, onPct: (n: number) => void): Promise<void> {
  if (config.demo) return demoUpload(onPct);
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("PUT", url);
    for (const [k, v] of Object.entries(headers)) if (k.toLowerCase() !== "content-length") xhr.setRequestHeader(k, v);
    xhr.upload.onprogress = (e) => e.lengthComputable && onPct(Math.round((e.loaded / e.total) * 100));
    xhr.onload = () => (xhr.status >= 200 && xhr.status < 300 ? resolve() : reject(new Error(`Upload failed (${xhr.status})`)));
    xhr.onerror = () => reject(new Error("Upload failed: network error"));
    xhr.send(body);
  });
}

/** Demo build: nothing leaves the phone; the progress bar fills in about a second. */
async function demoUpload(onPct: (n: number) => void): Promise<void> {
  for (const pct of [20, 45, 70, 100]) {
    await new Promise((r) => setTimeout(r, 250));
    onPct(pct);
  }
}

const AUDIENCE = ["Everyone", "Friends", "Only me"] as const;
const AUDIENCE_VALUE: Record<(typeof AUDIENCE)[number], Schemas["VideoAudience"]> = { Everyone: "everyone", Friends: "friends", "Only me": "only_me" };
const MAX_LOCATION = 60;

/** Schedule presets: in an hour, this evening, tomorrow morning, in 3 days, in a week. */
function schedulePresets(now = new Date()): { label: string; at: Date }[] {
  const at = (days: number, h: number) => {
    const d = new Date(now);
    d.setDate(d.getDate() + days);
    d.setHours(h, 0, 0, 0);
    return d;
  };
  const out = [{ label: "In 1 hour", at: new Date(Math.ceil((now.getTime() + 3_600_000) / 300_000) * 300_000) }];
  const evening = at(0, 20);
  if (evening.getTime() - now.getTime() > 30 * 60_000) out.push({ label: "Tonight 8 PM", at: evening });
  out.push({ label: "Tomorrow 9 AM", at: at(1, 9) }, { label: "In 3 days", at: at(3, 18) }, { label: "In a week", at: at(7, 18) });
  return out;
}

function when(d: Date): string {
  return d.toLocaleString(undefined, { weekday: "short", day: "numeric", month: "short", hour: "numeric", minute: "2-digit" });
}
interface PostDefaults {
  audience: (typeof AUDIENCE)[number];
  comments: boolean;
  duet: boolean;
}

function typeFor(uri: string): string {
  if (/\.jpe?g$/i.test(uri)) return "image/jpeg";
  if (/\.png$/i.test(uri)) return "image/png";
  if (/\.mov$/i.test(uri)) return "video/quicktime";
  if (/\.webm$/i.test(uri)) return "video/webm";
  return "video/mp4";
}

export default function Post() {
  const { api } = useApi();
  const creation = useCreation();
  const [defaults, setDefaults] = usePref<PostDefaults>("post.defaults", { audience: "Everyone", comments: true, duet: true });
  const [drafts, setDrafts] = usePref<{ caption: string; at: string }[]>("post.drafts", []);
  const [draftSaved, setDraftSaved] = useState(false);
  const insets = useSafeAreaInsets();
  const [video, setVideo] = useState<Picked | null>(null);
  const [caption, setCaption] = useState("");
  const [phase, setPhase] = useState<Phase>({ kind: "idle" });
  const [location, setLocation] = useState("");
  const [coverMs, setCoverMs] = useState(1000);
  const [coverOpen, setCoverOpen] = useState(false);
  const [publishAt, setPublishAt] = useState<Date | null>(null);
  const presets = schedulePresets();
  const typeOk = video ? ACCEPTED.includes(video.type as ContentType) : false;
  const busy = phase.kind === "uploading";

  useEffect(() => {
    if (video) return;
    if (creation.kind === "text" && creation.text) {
      // A text post uploads its words; the media worker draws them.
      const file = new Blob([creation.text], { type: "text/plain" });
      setVideo({ uri: "", name: "Text post", type: "text/plain", size: file.size, file });
    } else if (creation.uri) setVideo({ uri: creation.uri, name: creation.kind === "photo" ? "Photo" : "Recorded clip", type: typeFor(creation.uri), size: 0 });
  }, [creation.uri, creation.kind, creation.text, video]);

  const insert = (t: string) => setCaption((c) => (c && !c.endsWith(" ") ? `${c} ${t}` : `${c}${t}`));
  function saveDraft() {
    if (!caption.trim()) return;
    setDrafts([{ caption: caption.trim(), at: new Date().toISOString() }, ...drafts].slice(0, 20));
    setDraftSaved(true);
  }

  async function pick() {
    const r = await ImagePicker.launchImageLibraryAsync({ mediaTypes: ["videos", "images"], allowsEditing: false, quality: 1 });
    const a = r.canceled ? undefined : r.assets[0];
    if (!a) return;
    setCreation({ kind: a.type === "image" ? "photo" : "video", edit: {}, text: undefined, remix: null });
    setVideo({
      uri: a.uri,
      name: a.fileName ?? "video",
      type: a.mimeType ?? a.file?.type ?? "",
      size: a.fileSize ?? a.file?.size ?? 0,
      file: a.file,
    });
    setPhase({ kind: "idle" });
  }

  const look = lookForUpload(creation.look);
  const edit = editForUpload(creation.edit);
  const isVideo = !!video && video.type.startsWith("video/");
  // The Duet or Stitch, without the handle kept for display.
  const remix = creation.remix ? (({ by: _by, ...r }) => r)(creation.remix) : null;
  async function post() {
    if (!video || !typeOk) return;
    try {
      setPhase({ kind: "uploading", pct: 0 });
      const body = video.file ?? (await (await fetch(video.uri)).blob());
      const ticket = unwrap(
        await api.POST("/videos/uploads", {
          params: { header: { "Idempotency-Key": Crypto.randomUUID() } },
          body: {
            content_type: video.type as ContentType,
            size_bytes: body.size,
            ...(caption.trim() ? { caption: caption.trim() } : {}),
            ...(look ? { look: look as Schemas["CameraLook"] } : {}),
            ...(edit ? { edit } : {}),
            ...(creation.sound?.id ? { sound_id: creation.sound.id } : {}),
            ...(remix && isVideo ? { remix } : {}),
            audience: AUDIENCE_VALUE[defaults.audience],
            allow_comments: defaults.comments,
            allow_duet: defaults.duet,
            ...(location.trim() ? { location: location.trim() } : {}),
            ...(coverOpen && isVideo ? { cover_ms: Math.round(coverMs) } : {}),
            ...(publishAt ? { publish_at: publishAt.toISOString() } : {}),
          },
        }),
      );
      if (config.demo && isVideo) attachDemoUpload(ticket.video_id, video.uri);
      await putWithProgress(ticket.upload_url, body, ticket.required_headers, (pct) => setPhase({ kind: "uploading", pct }));
      unwrap(await api.POST("/videos/{video_id}/complete", { params: { path: { video_id: ticket.video_id } } }));
      setPhase({ kind: "done" });
      setCreation({ uri: null, edit: {}, kind: "video", text: undefined, remix: null });
    } catch (e) {
      setPhase({ kind: "error", message: (e as Error).message });
    }
  }

  return (
    <Screen style={{ paddingTop: insets.top }}>
      <View style={styles.header}>
        <Pressable onPress={() => (router.canGoBack() ? router.back() : router.replace("/feed"))} accessibilityRole="button" accessibilityLabel="Back" hitSlop={8} style={styles.back}>
          <Icon name="arrow-back-ios-new" size={22} />
        </Pressable>
        <Text style={styles.title} accessibilityRole="header">
          Post
        </Text>
      </View>
      <ScrollView contentContainerStyle={styles.body} keyboardShouldPersistTaps="handled">
        <View style={styles.row}>
          <TextInput
            style={styles.caption}
            multiline
            maxLength={MAX_CAPTION}
            placeholder="Describe your video. Add #hashtags."
            placeholderTextColor={color.muted}
            value={caption}
            onChangeText={setCaption}
            accessibilityLabel="Description"
            autoFocus
          />
          <Pressable style={styles.cover} onPress={() => void pick()} disabled={busy} accessibilityRole="button" accessibilityLabel={video ? "Replace video" : "Select a video"}>
            <Icon name={video ? (typeOk ? "check-circle" : "error") : "video-library"} size={28} tint={video ? (typeOk ? color.accent : color.live) : color.muted} />
            <View style={styles.coverBar}>
              <Text style={styles.coverLabel}>{video ? "Replace video" : "Select a video"}</Text>
            </View>
          </Pressable>
        </View>
        <View style={styles.chips}>
          <Pressable style={styles.chip} onPress={() => insert("#")} accessibilityRole="button">
            <Text style={styles.chipText}># Hashtags</Text>
          </Pressable>
          <Pressable style={styles.chip} onPress={() => insert("@")} accessibilityRole="button">
            <Text style={styles.chipText}>@ Mention</Text>
          </Pressable>
          <Pressable style={styles.chip} onPress={() => insert("https://")} accessibilityRole="button">
            <Icon name="link" size={16} />
            <Text style={styles.chipText}>Link</Text>
          </Pressable>
          <Text style={styles.count}>
            {caption.length}/{MAX_CAPTION}
          </Text>
        </View>
        {creation.sound ? (
          <View style={styles.fileRow}>
            <Icon name="music-note" tint={color.muted} />
            <Text style={styles.fileName}>
              {creation.sound.t} · {creation.sound.a}
            </Text>
          </View>
        ) : null}
        {video ? (
          <View style={styles.fileRow}>
            <Icon name="movie" tint={color.muted} />
            <View style={{ flex: 1 }}>
              <Text style={styles.fileName} numberOfLines={1}>
                {video.name}
              </Text>
              <Text style={styles.fileMeta}>
                {video.size ? `${(video.size / 1_000_000).toFixed(1)} MB · ` : ""}{typeOk ? video.type : "MP4, MOV, WebM, JPEG or PNG only"}
              </Text>
            </View>
          </View>
        ) : null}
        {video ? (
          <Group>
            {remix && isVideo ? (
              <Row
                icon={remix.kind === "stitch" ? "content-cut" : "view-column"}
                label={remix.kind === "stitch" ? "Stitch with" : "Duet with"}
                sub="Joined with the other video after you post"
                value={creation.remix?.by ? `@${creation.remix.by}` : "their video"}
              />
            ) : null}
            <Row
              icon="auto-awesome"
              label="Edit, filters & effects"
              value={[look ? describeLook(look) : "", edit ? describeEdit(edit) : ""].filter(Boolean).join(" · ") || "None"}
              onPress={() => {
                if (video.uri) setCreation({ uri: video.uri });
                router.push({ pathname: "/edit", params: { from: "post" } });
              }}
              last
            />
          </Group>
        ) : null}
        {video && typeOk && isVideo ? (
          <Group>
            <Row icon="image" label="Cover" value={coverOpen ? `${(coverMs / 1000).toFixed(1)} s` : "Auto"} onPress={() => setCoverOpen(!coverOpen)} last />
          </Group>
        ) : null}
        {video && typeOk && isVideo && coverOpen ? <CoverPicker uri={video.uri} ms={coverMs} onChange={setCoverMs} /> : null}
        <View style={styles.place}>
          <Icon name="location-on" size={20} tint={color.text2} />
          <TextInput
            style={styles.placeInput}
            maxLength={MAX_LOCATION}
            placeholder="Add location"
            placeholderTextColor={color.muted}
            value={location}
            onChangeText={setLocation}
            accessibilityLabel="Location"
          />
        </View>
        <Group>
          <Row
            icon="public"
            label="Who can watch"
            value={defaults.audience}
            onPress={() => setDefaults({ ...defaults, audience: AUDIENCE[(AUDIENCE.indexOf(defaults.audience) + 1) % AUDIENCE.length]! })}
          />
          <Row icon="chat" label="Allow comments" toggle={{ value: defaults.comments, onChange: (v) => setDefaults({ ...defaults, comments: v }) }} />
          <Row icon="view-agenda" label="Allow Duet & Stitch" toggle={{ value: defaults.duet, onChange: (v) => setDefaults({ ...defaults, duet: v }) }} />
          <Row
            icon="schedule"
            label="Schedule"
            sub={publishAt ? `Publishes ${when(publishAt)}` : undefined}
            toggle={{ value: !!publishAt, onChange: (v) => setPublishAt(v ? presets[0]!.at : null) }}
            last
          />
        </Group>
        {publishAt ? (
          <View style={styles.chips}>
            {presets.map((p) => (
              <Chip key={p.label} label={p.label} selected={p.at.getTime() === publishAt.getTime()} onPress={() => setPublishAt(p.at)} />
            ))}
          </View>
        ) : null}
        <Text style={styles.fileMeta}>
          {defaults.audience === "Everyone"
            ? "Who can watch, comments and Duet & Stitch are also kept on this phone as your posting defaults."
            : `${defaults.audience === "Friends" ? "Only friends (people who follow each other with you)" : "Only you"} can watch. It stays out of For You and search.`}
        </Text>
        {draftSaved ? <Notice tone="ok" title="Saved to drafts on this phone." detail={`${drafts.length} draft${drafts.length === 1 ? "" : "s"}`} /> : null}
        {phase.kind === "uploading" ? (
          <View style={styles.progress} accessibilityRole="progressbar" accessibilityValue={{ min: 0, max: 100, now: phase.pct }} accessibilityLabel="Upload progress">
            <View style={[styles.progressFill, { width: `${phase.pct}%` }]} />
          </View>
        ) : null}
        {phase.kind === "error" ? <Notice title="Upload failed" detail={phase.message} /> : null}
        {phase.kind === "done" ? (
          <Notice
            tone="ok"
            title={publishAt ? "Scheduled." : "Uploaded."}
            detail={publishAt ? `Your video is being checked and will be published ${when(publishAt)}.` : "Your video is being checked and will appear in the feed once it is published."}
          />
        ) : null}
      </ScrollView>
      <View style={[styles.footer, { paddingBottom: Math.max(insets.bottom, 16) }]}>
        {phase.kind === "done" ? (
          <Button label="Back to feed" variant="secondary" onPress={() => router.replace("/feed")} style={{ flex: 1 }} />
        ) : (
          <>
            <Button label="Drafts" icon="drafts" variant="secondary" onPress={saveDraft} disabled={busy || !caption.trim()} style={{ flex: 1 }} />
            <Button label={busy ? "Uploading…" : publishAt ? "Schedule" : "Post"} icon={publishAt ? "schedule" : "arrow-upward"} onPress={() => void post()} disabled={!video || !typeOk} busy={busy} style={{ flex: 1.6 }} />
          </>
        )}
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  header: { height: 52, flexDirection: "row", alignItems: "center", justifyContent: "center" },
  back: { position: "absolute", left: 16, top: 14 },
  title: { fontFamily: font.uiBold, fontSize: 15, color: color.text },
  body: { padding: 16, gap: 16 },
  row: { flexDirection: "row", gap: 16 },
  caption: { flex: 1, minHeight: 120, fontFamily: font.ui, fontSize: 15, lineHeight: 21, color: color.text, textAlignVertical: "top" },
  cover: { width: 100, height: 134, borderRadius: radius.md, backgroundColor: color.surface2, alignItems: "center", justifyContent: "center", overflow: "hidden" },
  coverBar: { position: "absolute", left: 0, right: 0, bottom: 0, backgroundColor: "rgba(15,14,13,0.75)", paddingVertical: 5, alignItems: "center" },
  coverLabel: { fontFamily: font.uiBold, fontSize: 11, color: color.text },
  chips: { flexDirection: "row", alignItems: "center", gap: 8, flexWrap: "wrap" },
  chip: { flexDirection: "row", alignItems: "center", gap: 4, backgroundColor: color.surface3, borderRadius: radius.pill, paddingHorizontal: 12, minHeight: 34 },
  chipText: { fontFamily: font.uiBold, fontSize: 13, color: color.text },
  count: { marginLeft: "auto", fontFamily: font.ui, fontSize: 12, color: color.muted },
  fileRow: { flexDirection: "row", alignItems: "center", gap: 12, paddingVertical: 14, borderTopWidth: StyleSheet.hairlineWidth, borderBottomWidth: StyleSheet.hairlineWidth, borderColor: color.line2 },
  fileName: { fontFamily: font.uiMedium, fontSize: 14, color: color.text },
  fileMeta: { fontFamily: font.ui, fontSize: 12, color: color.muted },
  progress: { height: 6, borderRadius: 3, backgroundColor: color.surface3, overflow: "hidden" },
  progressFill: { height: 6, backgroundColor: color.accent },
  place: { flexDirection: "row", alignItems: "center", gap: 12, backgroundColor: color.surface2, borderRadius: radius.md, paddingHorizontal: 14, minHeight: 48 },
  placeInput: { flex: 1, fontFamily: font.ui, fontSize: 15, color: color.text, paddingVertical: 12 },
  footer: { flexDirection: "row", gap: 10, paddingHorizontal: 16, paddingTop: 8 },
});
