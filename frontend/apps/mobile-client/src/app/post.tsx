import { unwrap, type Schemas } from "@loop/api-client";
import * as Crypto from "expo-crypto";
import * as ImagePicker from "expo-image-picker";
import { Redirect, router } from "expo-router";
import { useState } from "react";
import { Pressable, ScrollView, StyleSheet, Text, TextInput, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Button, Icon, Notice, Screen } from "../components/ui";
import { useApi } from "../lib/api";
import { useAuth } from "../lib/auth";
import { color, font, radius } from "../lib/theme";

// Screen 12 Post composer. The video goes straight to object storage on a
// presigned URL; the API never sees the bytes. Cover editing, mentions,
// links, location, permission toggles and drafts wait for their APIs.
type ContentType = Schemas["StartUploadRequest"]["content_type"];
const ACCEPTED: ContentType[] = ["video/mp4", "video/quicktime", "video/webm"];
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

export default function Post() {
  const { signedIn } = useAuth();
  const { api } = useApi();
  const insets = useSafeAreaInsets();
  const [video, setVideo] = useState<Picked | null>(null);
  const [caption, setCaption] = useState("");
  const [phase, setPhase] = useState<Phase>({ kind: "idle" });
  const typeOk = video ? ACCEPTED.includes(video.type as ContentType) : false;
  const busy = phase.kind === "uploading";

  if (!signedIn) return <Redirect href="/" />;

  async function pick() {
    const r = await ImagePicker.launchImageLibraryAsync({ mediaTypes: ["videos"], allowsEditing: false, quality: 1 });
    const a = r.canceled ? undefined : r.assets[0];
    if (!a) return;
    setVideo({
      uri: a.uri,
      name: a.fileName ?? "video",
      type: a.mimeType ?? a.file?.type ?? "",
      size: a.fileSize ?? a.file?.size ?? 0,
      file: a.file,
    });
    setPhase({ kind: "idle" });
  }

  async function post() {
    if (!video || !typeOk) return;
    try {
      setPhase({ kind: "uploading", pct: 0 });
      const body = video.file ?? (await (await fetch(video.uri)).blob());
      const ticket = unwrap(
        await api.POST("/videos/uploads", {
          params: { header: { "Idempotency-Key": Crypto.randomUUID() } },
          body: { content_type: video.type as ContentType, size_bytes: body.size, ...(caption.trim() ? { caption: caption.trim() } : {}) },
        }),
      );
      await putWithProgress(ticket.upload_url, body, ticket.required_headers, (pct) => setPhase({ kind: "uploading", pct }));
      unwrap(await api.POST("/videos/{video_id}/complete", { params: { path: { video_id: ticket.video_id } } }));
      setPhase({ kind: "done" });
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
            <Text style={styles.coverLabel}>{video ? "Replace" : "Select video"}</Text>
          </Pressable>
        </View>
        <View style={styles.chips}>
          <Pressable style={styles.chip} onPress={() => setCaption((c) => (c && !c.endsWith(" ") ? `${c} #` : `${c}#`))} accessibilityRole="button">
            <Text style={styles.chipText}># Hashtags</Text>
          </Pressable>
          <Text style={styles.count}>
            {caption.length}/{MAX_CAPTION}
          </Text>
        </View>
        {video ? (
          <View style={styles.fileRow}>
            <Icon name="movie" tint={color.muted} />
            <View style={{ flex: 1 }}>
              <Text style={styles.fileName} numberOfLines={1}>
                {video.name}
              </Text>
              <Text style={styles.fileMeta}>
                {(video.size / 1_000_000).toFixed(1)} MB · {typeOk ? video.type : "MP4, MOV or WebM only"}
              </Text>
            </View>
          </View>
        ) : null}
        {phase.kind === "uploading" ? (
          <View style={styles.progress} accessibilityRole="progressbar" accessibilityValue={{ min: 0, max: 100, now: phase.pct }} accessibilityLabel="Upload progress">
            <View style={[styles.progressFill, { width: `${phase.pct}%` }]} />
          </View>
        ) : null}
        {phase.kind === "error" ? <Notice title="Upload failed" detail={phase.message} /> : null}
        {phase.kind === "done" ? <Notice tone="ok" title="Uploaded." detail="Your video is being checked and will appear in the feed once it is published." /> : null}
      </ScrollView>
      <View style={[styles.footer, { paddingBottom: Math.max(insets.bottom, 16) }]}>
        {phase.kind === "done" ? (
          <Button label="Back to feed" variant="secondary" onPress={() => router.replace("/feed")} style={{ flex: 1 }} />
        ) : (
          <Button label={busy ? "Uploading…" : "Post"} icon="arrow-upward" onPress={() => void post()} disabled={!video || !typeOk} busy={busy} style={{ flex: 1 }} />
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
  cover: { width: 100, height: 140, borderRadius: radius.md, backgroundColor: color.surface, alignItems: "center", justifyContent: "center", gap: 8 },
  coverLabel: { fontFamily: font.uiBold, fontSize: 11, color: color.text },
  chips: { flexDirection: "row", alignItems: "center", gap: 8 },
  chip: { backgroundColor: color.surface3, borderRadius: radius.pill, paddingHorizontal: 14, paddingVertical: 9 },
  chipText: { fontFamily: font.uiBold, fontSize: 13, color: color.text },
  count: { marginLeft: "auto", fontFamily: font.ui, fontSize: 12, color: color.muted },
  fileRow: { flexDirection: "row", alignItems: "center", gap: 12, paddingVertical: 14, borderTopWidth: StyleSheet.hairlineWidth, borderBottomWidth: StyleSheet.hairlineWidth, borderColor: color.line2 },
  fileName: { fontFamily: font.uiMedium, fontSize: 14, color: color.text },
  fileMeta: { fontFamily: font.ui, fontSize: 12, color: color.muted },
  progress: { height: 6, borderRadius: 3, backgroundColor: color.surface3, overflow: "hidden" },
  progressFill: { height: 6, backgroundColor: color.accent },
  footer: { flexDirection: "row", paddingHorizontal: 16, paddingTop: 8 },
});
