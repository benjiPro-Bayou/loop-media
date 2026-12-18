import { unwrap, type Comment, type Video } from "@loop/api-client";
import * as Crypto from "expo-crypto";
import { useCallback, useEffect, useState } from "react";
import { ActivityIndicator, FlatList, KeyboardAvoidingView, Modal, Platform, Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { useApi } from "../lib/api";
import { creatorLabel, timeAgo } from "../lib/format";
import { color, font, radius } from "../lib/theme";
import { Avatar, Icon, Notice } from "./ui";

const MAX_COMMENT = 500;

// Screen 05 Comments: a bottom sheet over the video. Likes, replies,
// badges and the total count wait for their APIs.
export function CommentsSheet({ video, onClose }: { video: Video | null; onClose: () => void }) {
  const { api, me } = useApi();
  const insets = useSafeAreaInsets();
  const [items, setItems] = useState<Comment[]>([]);
  const [cursor, setCursor] = useState<string | null | undefined>(undefined);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [draft, setDraft] = useState("");
  const [sending, setSending] = useState(false);

  const load = useCallback(
    async (from: string | undefined) => {
      if (!video) return;
      setLoading(true);
      try {
        const page = unwrap(
          await api.GET("/videos/{video_id}/comments", { params: { path: { video_id: video.id }, query: { limit: 20, ...(from ? { cursor: from } : {}) } } }),
        );
        setItems((prev) => (from ? [...prev, ...page.items] : page.items));
        setCursor(page.next_cursor);
      } catch (e) {
        setError((e as Error).message);
      } finally {
        setLoading(false);
      }
    },
    [api, video],
  );

  useEffect(() => {
    setItems([]);
    setCursor(undefined);
    setError(null);
    setDraft("");
    if (video) void load(undefined);
  }, [video, load]);

  async function send() {
    const body = draft.trim();
    if (!video || !body) return;
    setSending(true);
    setError(null);
    try {
      const c = unwrap(
        await api.POST("/videos/{video_id}/comments", {
          params: { path: { video_id: video.id }, header: { "Idempotency-Key": Crypto.randomUUID() } },
          body: { body },
        }),
      );
      setItems((prev) => [c, ...prev]);
      setDraft("");
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setSending(false);
    }
  }

  const meLabel = me?.handle ?? "me";
  return (
    <Modal visible={!!video} transparent animationType="slide" onRequestClose={onClose}>
      <Pressable style={styles.scrim} onPress={onClose} accessibilityLabel="Close comments" />
      <KeyboardAvoidingView behavior={Platform.OS === "ios" ? "padding" : undefined} style={styles.sheet} accessibilityViewIsModal>
        <View style={styles.grabber} />
        <View style={styles.header}>
          <Text style={styles.title} accessibilityRole="header">
            Comments
          </Text>
          <Pressable onPress={onClose} accessibilityRole="button" accessibilityLabel="Close" style={styles.close} hitSlop={8}>
            <Icon name="close" />
          </Pressable>
        </View>
        {error ? (
          <View style={{ paddingHorizontal: 16 }}>
            <Notice title="Something went wrong" detail={error} />
          </View>
        ) : null}
        <FlatList
          data={items}
          keyExtractor={(c) => c.id}
          contentContainerStyle={{ paddingHorizontal: 16, paddingBottom: 12, gap: 18 }}
          onEndReached={() => cursor && !loading && void load(cursor)}
          ListEmptyComponent={loading ? <ActivityIndicator color={color.muted} /> : <Text style={styles.empty}>No comments yet. Start the conversation.</Text>}
          renderItem={({ item }) => {
            const name = item.author_id === me?.id ? meLabel : creatorLabel(item.author_id);
            return (
              <View style={styles.comment}>
                <Avatar name={name} size={36} />
                <View style={{ flex: 1, gap: 3 }}>
                  <Text style={styles.author}>{name}</Text>
                  <Text style={styles.body}>{item.body}</Text>
                  <Text style={styles.meta}>{timeAgo(item.created_at)}</Text>
                </View>
              </View>
            );
          }}
        />
        {video?.allow_comments === false && video.creator_id !== me?.id ? (
          <Text style={[styles.meta, styles.off, { paddingBottom: Math.max(insets.bottom, 16) }]}>The creator turned comments off for this video.</Text>
        ) : (
          <View style={[styles.composer, { paddingBottom: Math.max(insets.bottom, 12) }]}>
            <Avatar name={meLabel} size={36} />
            <View style={styles.inputWrap}>
              <TextInput
                style={styles.input}
                placeholder="Add comment…"
                placeholderTextColor={color.muted}
                value={draft}
                onChangeText={setDraft}
                maxLength={MAX_COMMENT}
                accessibilityLabel="Add comment"
                onSubmitEditing={() => void send()}
                returnKeyType="send"
              />
              <Pressable
                onPress={() => void send()}
                disabled={!draft.trim() || sending}
                accessibilityRole="button"
                accessibilityLabel="Send comment"
                hitSlop={8}
              >
                {sending ? <ActivityIndicator color={color.accent} /> : <Icon name="send" tint={draft.trim() ? color.accent : color.muted2} />}
              </Pressable>
            </View>
          </View>
        )}
      </KeyboardAvoidingView>
    </Modal>
  );
}

const styles = StyleSheet.create({
  off: { padding: 16, textAlign: "center" },
  scrim: { flex: 3, backgroundColor: "rgba(0,0,0,0.35)" },
  sheet: { flex: 7, backgroundColor: color.surface, borderTopLeftRadius: radius.lg, borderTopRightRadius: radius.lg },
  grabber: { alignSelf: "center", width: 36, height: 4, borderRadius: 2, backgroundColor: color.line2, marginTop: 8 },
  header: { height: 44, alignItems: "center", justifyContent: "center" },
  title: { fontFamily: font.uiBold, color: color.text, fontSize: 14 },
  close: { position: "absolute", right: 12, top: 8 },
  comment: { flexDirection: "row", gap: 12 },
  author: { fontFamily: font.uiBold, color: color.muted, fontSize: 13 },
  body: { fontFamily: font.ui, color: color.text, fontSize: 14, lineHeight: 20 },
  meta: { fontFamily: font.ui, color: color.muted2, fontSize: 12 },
  empty: { fontFamily: font.ui, color: color.muted, textAlign: "center", marginTop: 24 },
  composer: {
    flexDirection: "row",
    alignItems: "center",
    gap: 10,
    paddingHorizontal: 14,
    paddingTop: 12,
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: color.line2,
  },
  inputWrap: { flex: 1, flexDirection: "row", alignItems: "center", backgroundColor: color.surface3, borderRadius: radius.pill, paddingHorizontal: 14, minHeight: 42 },
  input: { flex: 1, fontFamily: font.ui, color: color.text, fontSize: 14, paddingVertical: 10 },
});
