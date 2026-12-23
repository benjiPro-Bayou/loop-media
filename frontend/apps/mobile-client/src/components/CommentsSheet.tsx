import type { Comment, Video } from "@loop/api-client";
import { router } from "expo-router";
import { useEffect, useRef, useState, type ComponentRef } from "react";
import { ActivityIndicator, FlatList, KeyboardAvoidingView, Modal, Platform, Pressable, ScrollView, StyleSheet, Text, TextInput, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { useApi } from "../lib/api";
import { GIFT_TINT, giftIcon, useGifts, useWallet, type Gift } from "../lib/coins";
import { bestComment, MAX_COMMENT, useComments, type CommentSort } from "../lib/comments";
import { toggle } from "../lib/engagement";
import { timeAgo } from "../lib/format";
import { reportReasons } from "../lib/preview";
import { color, font, radius } from "../lib/theme";
import { compact, useProfile } from "../lib/videos";
import { Chip, IconButton, Row, SmallButton } from "./kit";
import { Avatar, Button, Icon, Notice } from "./ui";

// Screen 05 Comments: a bottom sheet over the video (ADR 0059). Anyone can
// like, reply and report; authors edit and delete their own; the video's
// creator can delete, pin, and send a gift for a comment (ADR 0060). Menus
// open inside the sheet, because iOS shows one modal at a time.
type Panel = { kind: "menu" | "delete" | "report" | "gift"; comment: Comment };
type Mode = { kind: "reply" | "edit"; comment: Comment };

export function CommentsSheet({ video, onClose }: { video: Video | null; onClose: () => void }) {
  const { me } = useApi();
  const insets = useSafeAreaInsets();
  const list = useComments(video?.id);
  const { load } = list;
  const [sort, setSort] = useState<CommentSort>("top");
  const [error, setError] = useState<string | null>(null);
  const [draft, setDraft] = useState("");
  const [mode, setMode] = useState<Mode | null>(null);
  const [sending, setSending] = useState(false);
  const [panel, setPanel] = useState<Panel | null>(null);
  const [notRewarding, setNotRewarding] = useState(false);
  const input = useRef<ComponentRef<typeof TextInput>>(null);

  /** Runs a change and shows the server's reason when it is refused. */
  async function run(fn: () => Promise<unknown>): Promise<boolean> {
    setError(null);
    try {
      await fn();
      return true;
    } catch (e) {
      setError((e as Error).message);
      return false;
    }
  }

  useEffect(() => {
    setError(null);
    setDraft("");
    setMode(null);
    setPanel(null);
    setNotRewarding(false);
  }, [video?.id]);
  useEffect(() => {
    if (video) load(sort).catch((e: Error) => setError(e.message));
  }, [video, sort, load]);

  const mine = !!video && video.creator_id === me?.id;
  const best = mine && !notRewarding ? bestComment(list.items, video.creator_id) : undefined;
  const closed = video?.allow_comments === false && !mine;

  function start(next: Mode | null) {
    setMode(next);
    setDraft(next?.kind === "edit" ? next.comment.body : "");
    if (next) setTimeout(() => input.current?.focus(), 50);
  }

  async function send() {
    const body = draft.trim();
    if (!video || !body || sending) return;
    setSending(true);
    const ok = await run(() => {
      if (mode?.kind === "edit") return list.edit(mode.comment, body);
      // Replies are one level deep: answering a reply answers its thread.
      const to = mode ? (list.items.find((c) => c.id === (mode.comment.parent_id ?? mode.comment.id)) ?? mode.comment) : undefined;
      return list.add(body, to);
    });
    setSending(false);
    if (ok) start(null);
  }

  const openProfile = (id: string) => {
    onClose();
    router.push({ pathname: "/u/[id]", params: { id } });
  };
  const row = (c: Comment) => (
    <CommentRow
      comment={c}
      creatorId={video?.creator_id}
      onProfile={() => openProfile(c.author_id)}
      onLike={() => void run(() => list.like(c))}
      onReply={closed ? undefined : () => start({ kind: "reply", comment: c })}
      onMenu={() => setPanel({ kind: "menu", comment: c })}
    />
  );

  return (
    <Modal visible={!!video} transparent animationType="slide" onRequestClose={() => (panel ? setPanel(null) : onClose())}>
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
          <View style={{ paddingHorizontal: 16, paddingBottom: 8 }}>
            <Notice title="Something went wrong" detail={error} />
          </View>
        ) : null}
        {panel ? (
          <CommentPanel
            key={panel.kind + panel.comment.id}
            panel={panel}
            mine={mine}
            onPanel={(kind) => setPanel(kind ? { kind, comment: panel.comment } : null)}
            onEdit={() => {
              setPanel(null);
              start({ kind: "edit", comment: panel.comment });
            }}
            onDelete={() => run(() => list.remove(panel.comment)).then(() => setPanel(null))}
            onPin={() => run(() => list.pin(panel.comment, !panel.comment.pinned)).then(() => setPanel(null))}
            onBlock={() =>
              run(async () => {
                if (!(await toggle("block", panel.comment.author_id, true))) throw new Error("They could not be blocked. Try again.");
                await list.load(sort);
              }).then(() => setPanel(null))
            }
            onGift={(g) => list.gift(panel.comment, g)}
            onLeave={onClose}
            bottom={Math.max(insets.bottom, 12)}
          />
        ) : (
          <>
            <View style={styles.sorts}>
              <Chip label="Top" selected={sort === "top"} onPress={() => setSort("top")} />
              <Chip label="Oldest first" selected={sort === "oldest"} onPress={() => setSort("oldest")} />
            </View>
            <FlatList
              data={list.items}
              keyExtractor={(c) => c.id}
              contentContainerStyle={{ paddingHorizontal: 16, paddingBottom: 12, gap: 18 }}
              keyboardShouldPersistTaps="handled"
              onEndReached={() => list.cursor && !list.loading && void run(() => list.load(sort, list.cursor!))}
              ListHeaderComponent={best ? <RewardBanner comment={best} onGift={() => setPanel({ kind: "gift", comment: best })} onDismiss={() => setNotRewarding(true)} /> : undefined}
              ListEmptyComponent={list.loading ? <ActivityIndicator accessibilityLabel="Loading" color={color.muted} /> : <Text style={styles.empty}>No comments yet. Start the conversation.</Text>}
              renderItem={({ item }) => {
                const open = list.replies[item.id];
                const left = item.replies_count - (open?.items.length ?? 0);
                return (
                  <View style={{ gap: 14 }}>
                    {row(item)}
                    {open ? (
                      <View style={styles.replies}>
                        {open.items.map((r) => (
                          <View key={r.id}>{row(r)}</View>
                        ))}
                      </View>
                    ) : null}
                    {item.replies_count > 0 ? (
                      <Pressable
                        style={styles.more}
                        accessibilityRole="button"
                        onPress={() => (open && !open.cursor ? list.hideReplies(item.id) : void run(() => list.loadReplies(item.id, open?.cursor)))}
                      >
                        <Text style={styles.action}>
                          {!open ? `View ${item.replies_count === 1 ? "1 reply" : `${compact(item.replies_count)} replies`}` : open.cursor ? `View ${compact(Math.max(1, left))} more` : "Hide replies"}
                        </Text>
                      </Pressable>
                    ) : null}
                  </View>
                );
              }}
            />
            {closed ? (
              <Text style={[styles.meta, styles.off, { paddingBottom: Math.max(insets.bottom, 16) }]}>The creator turned comments off for this video.</Text>
            ) : (
              <View style={[styles.composer, { paddingBottom: Math.max(insets.bottom, 12) }]}>
                {mode ? <ModeBar mode={mode} onCancel={() => start(null)} /> : null}
                <View style={styles.composerRow}>
                  <Avatar name={me?.display_name ?? "me"} src={me?.photo_url} size={36} />
                  <View style={styles.inputWrap}>
                    <TextInput
                      ref={input}
                      style={styles.input}
                      placeholder={mode?.kind === "reply" ? "Add reply…" : "Add comment…"}
                      placeholderTextColor={color.muted}
                      value={draft}
                      onChangeText={setDraft}
                      maxLength={MAX_COMMENT}
                      accessibilityLabel={mode?.kind === "edit" ? "Edit comment" : mode?.kind === "reply" ? "Add reply" : "Add comment"}
                      onSubmitEditing={() => void send()}
                      returnKeyType="send"
                    />
                    <Pressable
                      onPress={() => void send()}
                      disabled={!draft.trim() || sending}
                      accessibilityRole="button"
                      accessibilityLabel={mode?.kind === "edit" ? "Save comment" : "Send comment"}
                      hitSlop={8}
                    >
                      {sending ? (
                        <ActivityIndicator accessibilityLabel="Loading" color={color.accent} />
                      ) : (
                        <Icon name={mode?.kind === "edit" ? "check" : "send"} tint={draft.trim() ? color.accent : color.muted2} />
                      )}
                    </Pressable>
                  </View>
                </View>
              </View>
            )}
          </>
        )}
      </KeyboardAvoidingView>
    </Modal>
  );
}

/** "@handle" once the profile has loaded. */
function useHandle(id: string): string {
  const { profile } = useProfile(id, { fresh: false });
  return profile ? `@${profile.handle}` : "…";
}

function CommentRow({
  comment: c,
  creatorId,
  onProfile,
  onLike,
  onReply,
  onMenu,
}: {
  comment: Comment;
  creatorId: string | undefined;
  onProfile: () => void;
  onLike: () => void;
  onReply: (() => void) | undefined;
  onMenu: () => void;
}) {
  const { profile } = useProfile(c.author_id, { fresh: false });
  const handle = profile ? `@${profile.handle}` : "…";
  const small = !!c.parent_id;
  return (
    <View style={styles.comment}>
      <Pressable onPress={onProfile} accessibilityRole="link" accessibilityLabel={`${handle}’s profile`}>
        <Avatar name={profile?.display_name ?? "?"} src={profile?.photo_url} size={small ? 26 : 36} />
      </Pressable>
      <View style={{ flex: 1, gap: 3 }}>
        <View style={styles.names}>
          <Text style={styles.author}>{handle}</Text>
          {c.author_id === creatorId ? <Text style={styles.creator}>Creator</Text> : null}
          {c.pinned ? (
            <View style={styles.badge}>
              <Icon name="push-pin" size={12} tint={color.muted} />
              <Text style={styles.meta}>Pinned</Text>
            </View>
          ) : null}
        </View>
        <Pressable onLongPress={onMenu} accessible={false}>
          <Text style={styles.body}>{c.body}</Text>
        </Pressable>
        {c.gifts ? (
          <View style={styles.gift} accessible accessibilityLabel={`The creator sent ${c.gifts.count === 1 ? `a ${c.gifts.name}` : `${c.gifts.count} gifts`}`}>
            <Icon name={giftIcon(c.gifts.icon)} size={14} tint={GIFT_TINT[c.gifts.name] ?? color.accent} />
            <Text style={styles.giftText}>
              {c.gifts.name}
              {c.gifts.count > 1 ? ` +${c.gifts.count - 1}` : ""} from the creator
            </Text>
          </View>
        ) : null}
        <View style={styles.metaRow}>
          <Text style={styles.meta}>
            {timeAgo(c.created_at)}
            {c.edited_at ? " · Edited" : ""}
          </Text>
          {onReply ? (
            <Pressable onPress={onReply} accessibilityRole="button" accessibilityLabel={`Reply to ${handle}`} hitSlop={10}>
              <Text style={styles.action}>Reply</Text>
            </Pressable>
          ) : null}
          <Pressable onPress={onMenu} accessibilityRole="button" accessibilityLabel={`More for ${handle}’s comment`} hitSlop={10}>
            <Icon name="more-horiz" size={18} tint={color.muted} />
          </Pressable>
        </View>
      </View>
      <Pressable
        onPress={onLike}
        style={styles.like}
        accessibilityRole="button"
        accessibilityLabel={`${c.liked ? "Unlike" : "Like"} ${handle}’s comment`}
        accessibilityState={{ selected: c.liked }}
        hitSlop={8}
      >
        <Icon name={c.liked ? "favorite" : "favorite-border"} size={18} tint={c.liked ? color.live : color.muted} />
        <Text style={styles.meta}>{c.likes_count ? compact(c.likes_count) : ""}</Text>
      </Pressable>
    </View>
  );
}

function RewardBanner({ comment, onGift, onDismiss }: { comment: Comment; onGift: () => void; onDismiss: () => void }) {
  const handle = useHandle(comment.author_id);
  return (
    <View style={styles.reward}>
      <Icon name="emoji-events" size={26} tint={color.accent} />
      <View style={{ flex: 1, gap: 2 }}>
        <Text style={styles.rewardTitle}>Reward your best commenter</Text>
        <Text style={styles.meta} numberOfLines={2}>
          {handle}: “{comment.body}”
        </Text>
      </View>
      <SmallButton label="Send gift" tone="accent" onPress={onGift} />
      <IconButton icon="close" label="Not now" size={18} tint={color.muted} onPress={onDismiss} />
    </View>
  );
}

function ModeBar({ mode, onCancel }: { mode: Mode; onCancel: () => void }) {
  const handle = useHandle(mode.comment.author_id);
  return (
    <View style={styles.modeBar}>
      <Text style={[styles.meta, { flex: 1 }]}>{mode.kind === "edit" ? "Editing your comment" : `Replying to ${handle}`}</Text>
      <Pressable onPress={onCancel} accessibilityRole="button" accessibilityLabel={mode.kind === "edit" ? "Cancel editing" : "Cancel reply"} hitSlop={10}>
        <Text style={styles.action}>Cancel</Text>
      </Pressable>
    </View>
  );
}

function CommentPanel({
  panel,
  mine,
  onPanel,
  onEdit,
  onDelete,
  onPin,
  onBlock,
  onGift,
  onLeave,
  bottom,
}: {
  panel: Panel;
  /** The caller made the video. */
  mine: boolean;
  onPanel: (kind: Panel["kind"] | null) => void;
  onEdit: () => void;
  onDelete: () => Promise<unknown>;
  onPin: () => Promise<unknown>;
  onBlock: () => Promise<unknown>;
  onGift: (g: Gift) => Promise<number>;
  /** Closes the whole sheet, before opening another screen. */
  onLeave: () => void;
  bottom: number;
}) {
  const { me } = useApi();
  const c = panel.comment;
  const handle = useHandle(c.author_id);
  const own = c.author_id === me?.id;
  const [busy, setBusy] = useState(false);
  const act = (fn: () => Promise<unknown>) => () => {
    setBusy(true);
    void fn().finally(() => setBusy(false));
  };
  const title = { menu: "Comment", delete: "Delete comment?", report: "Report comment", gift: "Send a gift" }[panel.kind];
  return (
    <View style={{ flex: 1, paddingBottom: bottom }}>
      <View style={styles.panelHead}>
        <IconButton icon="arrow-back" label="Back to comments" onPress={() => onPanel(null)} />
        <Text style={styles.panelTitle} accessibilityRole="header">
          {title}
        </Text>
      </View>
      <ScrollView contentContainerStyle={{ paddingHorizontal: 16, gap: 14 }}>
        <Text style={styles.quote} numberOfLines={4}>
          <Text style={styles.author}>{handle} </Text>
          {c.body}
        </Text>
        {panel.kind === "menu" ? (
          <View style={styles.group}>
            {mine && !own ? <Row icon="card-giftcard" label="Send a gift" sub="Reward this comment with coins" onPress={() => onPanel("gift")} /> : null}
            {mine && !c.parent_id ? <Row icon="push-pin" label={c.pinned ? "Unpin comment" : "Pin comment"} onPress={act(onPin)} chevron={false} /> : null}
            {own ? <Row icon="edit" label="Edit comment" onPress={onEdit} /> : null}
            {own || mine ? <Row icon="delete" label="Delete comment" tint={color.live} onPress={() => onPanel("delete")} last={own} /> : null}
            {!own ? <Row icon="outlined-flag" label="Report comment" onPress={() => onPanel("report")} /> : null}
            {!own ? <Row icon="block" label={`Block ${handle}`} sub="You won’t see each other’s comments" onPress={act(onBlock)} chevron={false} last /> : null}
          </View>
        ) : panel.kind === "delete" ? (
          <>
            <Text style={styles.body}>
              {c.replies_count > 0 && !c.parent_id ? `This also deletes its ${c.replies_count === 1 ? "reply" : `${c.replies_count} replies`}. ` : ""}
              {"This can’t be undone."}
            </Text>
            <Button label="Delete" busy={busy} onPress={act(onDelete)} style={{ backgroundColor: color.live }} />
            <Button label="Keep comment" variant="secondary" onPress={() => onPanel(null)} />
          </>
        ) : panel.kind === "report" ? (
          <>
            <Text style={styles.meta}>Reports are anonymous. {handle} won’t know who reported them.</Text>
            <View style={styles.group}>
              {reportReasons.map(([reason, icon], i) => (
                <Row
                  key={reason}
                  icon={icon}
                  label={reason}
                  last={i === reportReasons.length - 1}
                  onPress={() => {
                    onLeave();
                    router.push({ pathname: "/report", params: { comment: c.id, creator: handle, creatorId: c.author_id, reason } });
                  }}
                />
              ))}
            </View>
          </>
        ) : (
          <GiftPicker handle={handle} onGift={onGift} onDone={() => onPanel(null)} onLeave={onLeave} />
        )}
      </ScrollView>
    </View>
  );
}

function GiftPicker({ handle, onGift, onDone, onLeave }: { handle: string; onGift: (g: Gift) => Promise<number>; onDone: () => void; onLeave: () => void }) {
  const gifts = useGifts();
  const wallet = useWallet();
  const [balance, setBalance] = useState<number | null>(null);
  const [picked, setPicked] = useState<Gift | null>(null);
  const [sent, setSent] = useState<Gift | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const coins = balance ?? wallet.coins;
  const short = !!picked && coins !== null && coins < picked.coins;
  const buy = () => {
    onLeave();
    router.push("/coins");
  };
  if (sent) {
    return (
      <View style={{ alignItems: "center", gap: 12, paddingVertical: 12 }} accessibilityLiveRegion="polite">
        <Icon name={giftIcon(sent.icon)} size={56} tint={GIFT_TINT[sent.name] ?? color.accent} />
        <Text style={styles.rewardTitle}>
          {sent.name} sent to {handle}
        </Text>
        <Text style={styles.meta}>Everyone can see your gift on the comment.</Text>
        <Button label="Done" onPress={onDone} style={{ alignSelf: "stretch" }} />
      </View>
    );
  }
  return (
    <>
      <View style={styles.metaRow}>
        <Icon name="monetization-on" size={18} tint={color.accent} />
        <Text style={[styles.body, { flex: 1 }]}>{coins === null ? "…" : `${coins.toLocaleString("en")} coins`}</Text>
        <Pressable onPress={buy} accessibilityRole="button" hitSlop={10}>
          <Text style={styles.action}>Get coins</Text>
        </Pressable>
      </View>
      <View style={styles.giftGrid} accessibilityRole="radiogroup" accessibilityLabel="Gifts">
        {gifts.map((g) => (
          <Pressable
            key={g.id}
            onPress={() => {
              setPicked(g);
              setError(null);
            }}
            accessibilityRole="radio"
            aria-checked={picked?.id === g.id}
            accessibilityLabel={`${g.name}, ${g.coins} ${g.coins === 1 ? "coin" : "coins"}`}
            style={[styles.giftTile, picked?.id === g.id && { borderColor: color.accent }]}
          >
            <Icon name={giftIcon(g.icon)} size={30} tint={GIFT_TINT[g.name] ?? color.accent} />
            <Text style={styles.giftName}>{g.name}</Text>
            <Text style={styles.meta}>{g.coins}</Text>
          </Pressable>
        ))}
      </View>
      {error ? <Notice title="Your gift was not sent" detail={error} /> : null}
      <Button
        label={!picked ? "Pick a gift" : short ? "Get coins" : `Send ${picked.name}`}
        disabled={!picked}
        busy={busy}
        onPress={() => {
          if (!picked) return;
          if (short) return buy();
          setBusy(true);
          setError(null);
          onGift(picked)
            .then((left) => {
              setBalance(left);
              setSent(picked);
            })
            .catch((e: Error) => setError(e.message))
            .finally(() => setBusy(false));
        }}
      />
      <Text style={styles.meta}>{handle} earns from your gift. Only people who confirmed they are 18 or older can receive gifts.</Text>
    </>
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
  sorts: { flexDirection: "row", gap: 8, paddingHorizontal: 16, paddingBottom: 12 },
  comment: { flexDirection: "row", gap: 12 },
  replies: { marginLeft: 48, gap: 14 },
  more: { marginLeft: 48, minHeight: 28, justifyContent: "center" },
  names: { flexDirection: "row", alignItems: "center", flexWrap: "wrap", gap: 6 },
  author: { fontFamily: font.uiBold, color: color.muted, fontSize: 13 },
  creator: { fontFamily: font.uiBold, color: color.accent, fontSize: 12 },
  badge: { flexDirection: "row", alignItems: "center", gap: 2 },
  body: { fontFamily: font.ui, color: color.text, fontSize: 14, lineHeight: 20 },
  meta: { fontFamily: font.ui, color: color.muted, fontSize: 12 },
  metaRow: { flexDirection: "row", alignItems: "center", gap: 14, minHeight: 24 },
  action: { fontFamily: font.uiBold, color: color.text2, fontSize: 12 },
  like: { alignItems: "center", minWidth: 32, paddingTop: 4, gap: 2 },
  gift: { flexDirection: "row", alignItems: "center", alignSelf: "flex-start", gap: 5, backgroundColor: color.surface3, borderRadius: radius.pill, paddingHorizontal: 9, paddingVertical: 4, marginTop: 2 },
  giftText: { fontFamily: font.uiMedium, color: color.text2, fontSize: 12 },
  reward: { flexDirection: "row", alignItems: "center", gap: 10, backgroundColor: color.surface3, borderRadius: radius.md, paddingLeft: 12, paddingVertical: 10 },
  rewardTitle: { fontFamily: font.uiBold, color: color.text, fontSize: 14 },
  empty: { fontFamily: font.ui, color: color.muted, textAlign: "center", marginTop: 24 },
  composer: { paddingHorizontal: 14, paddingTop: 12, gap: 8, borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: color.line2 },
  composerRow: { flexDirection: "row", alignItems: "center", gap: 10 },
  modeBar: { flexDirection: "row", alignItems: "center", paddingHorizontal: 4 },
  inputWrap: { flex: 1, flexDirection: "row", alignItems: "center", backgroundColor: color.surface3, borderRadius: radius.pill, paddingHorizontal: 14, minHeight: 42 },
  input: { flex: 1, fontFamily: font.ui, color: color.text, fontSize: 14, paddingVertical: 10 },
  panelHead: { flexDirection: "row", alignItems: "center", paddingHorizontal: 8, paddingBottom: 6 },
  panelTitle: { fontFamily: font.uiBold, color: color.text, fontSize: 16 },
  quote: { fontFamily: font.ui, color: color.text, fontSize: 14, lineHeight: 20, backgroundColor: color.surface3, borderRadius: radius.md, padding: 12 },
  group: { backgroundColor: color.surface2, borderRadius: radius.md, overflow: "hidden" },
  giftGrid: { flexDirection: "row", flexWrap: "wrap", gap: 8 },
  giftTile: { flexBasis: "22%", flexGrow: 1, alignItems: "center", gap: 3, paddingVertical: 12, borderRadius: radius.md, borderWidth: 1.5, borderColor: "transparent", backgroundColor: color.surface3 },
  giftName: { fontFamily: font.uiMedium, color: color.text, fontSize: 12 },
});
