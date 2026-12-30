import { router, useLocalSearchParams } from "expo-router";
import { useState } from "react";
import { Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { Chip, Empty, Header, IconButton, PreviewTag, SectionLabel, SmallButton, Tile } from "../../components/kit";
import { FollowButton } from "../../components/FollowButton";
import { Avatar, Icon, Screen, type IconName } from "../../components/ui";
import { unwrap } from "@loop/api-client";
import { useApi } from "../../lib/api";
import { setWatchList } from "../../lib/discover";
import { useEngagement } from "../../lib/engagement";
import { timeAgo } from "../../lib/format";
import { useNotifications, type Notification } from "../../lib/inbox";
import { notifs, preview } from "../../lib/preview";
import { color, font } from "../../lib/theme";
import { useProfile } from "../../lib/videos";

// Screen 14 Activity: notifications filtered by kind, from /notifications
// (opening the screen marks them read). Preview test builds show the
// design's sample activity instead. Mentions come from comments and
// captions (ADR 0042).
const FILTERS = ["All", "Likes", "Comments", "Mentions", "Followers"] as const;
const KIND: Record<string, Notification["kind"][] | undefined> = { Likes: ["like"], Comments: ["comment", "comment_reply", "comment_gift"], Mentions: ["mention"], Followers: ["follow", "follow_request", "follow_accepted"] };

export default function Activity() {
  const params = useLocalSearchParams<{ f?: string }>();
  const [f, setF] = useState<string>(FILTERS.includes(params.f as never) ? params.f! : "All");
  const eng = useEngagement();
  const list = (preview ? notifs : []).filter((n) => f === "All" || n.kind === f);
  const live = useNotifications();
  const liveList = live.items.filter((n) => f === "All" || KIND[f]?.includes(n.kind));
  return (
    <Screen>
      <Header title="Activity" right={<IconButton icon="settings" label="Notification settings" onPress={() => router.push("/settings/notifications")} />} />
      <ScrollView horizontal showsHorizontalScrollIndicator={false} style={{ flexGrow: 0 }} contentContainerStyle={styles.chips}>
        {FILTERS.map((x) => (
          <Chip key={x} label={x} selected={x === f} onPress={() => setF(x)} />
        ))}
      </ScrollView>
      <ScrollView contentContainerStyle={{ paddingHorizontal: 14, paddingBottom: 24 }}>
        {list.length ? (
          <>
            <PreviewTag />
            <SectionLabel>Today</SectionLabel>
            {list.map((n) => {
              const followed = eng.has("follow", n.n);
              return (
                <View key={n.n + n.t} style={styles.row}>
                  <View>
                    <Avatar name={n.n} size={48} />
                    <View style={[styles.kind, { backgroundColor: n.bg }]}>
                      <Icon name={n.i} size={11} tint={color.onAccent} />
                    </View>
                  </View>
                  <Text style={styles.text}>
                    <Text style={styles.name}>{n.n} </Text>
                    {n.t} <Text style={styles.time}>{n.time}</Text>
                  </Text>
                  {n.follow ? (
                    <SmallButton label={followed ? "Friends" : "Follow back"} tone={followed ? "surface" : "accent"} onPress={() => void eng.toggle("follow", n.n)} />
                  ) : (
                    <Tile style={styles.thumb} a11y="Your video" onPress={() => router.push("/me")} />
                  )}
                </View>
              );
            })}
          </>
        ) : !preview && liveList.length ? (
          liveList.map((n) => <NotificationRow key={n.id} n={n} />)
        ) : !preview && live.loading ? null : (
          <Empty icon="notifications-none" title="No activity yet" detail={preview ? undefined : "Likes, comments, mentions and new followers show up here."} />
        )}
      </ScrollView>
    </Screen>
  );
}

const LOOK: Record<Notification["kind"], { icon: IconName; bg: string; text: string }> = {
  follow: { icon: "person-add", bg: color.accent, text: "started following you." },
  follow_request: { icon: "person-add", bg: color.accent, text: "asked to follow you." },
  follow_accepted: { icon: "how-to-reg", bg: color.accent, text: "accepted your follow request." },
  like: { icon: "favorite", bg: color.live, text: "liked your video." },
  comment: { icon: "chat-bubble", bg: color.accent, text: "commented on your video." },
  comment_reply: { icon: "reply", bg: color.accent, text: "replied to your comment." },
  comment_gift: { icon: "card-giftcard", bg: color.accent, text: "" },
  report_decided: { icon: "outlined-flag", bg: color.muted, text: "" },
  upload_rejected: { icon: "error-outline", bg: color.live, text: "" },
  support_reply: { icon: "support-agent", bg: color.accent, text: "" },
  account_action: { icon: "gavel", bg: color.live, text: "" },
  video_removed: { icon: "block", bg: color.live, text: "" },
  appeal_decided: { icon: "gavel", bg: color.accent, text: "" },
  mention: { icon: "alternate-email", bg: color.accent, text: "" },
  new_post: { icon: "video-library", bg: color.accent, text: "posted a new video." },
};

const ACCOUNT_TEXT: Record<string, string> = {
  restrict: "Your account was restricted: you can’t post, comment or message for now. Tap to see why and appeal.",
  suspend: "Your account was suspended. Tap to see why and appeal.",
  ban: "Your account was banned. Tap to see why and appeal.",
  reinstate: "Your account is back in good standing.",
  strike: "Your account received a strike. Tap to see your account status.",
};

function NotificationRow({ n }: { n: Notification }) {
  const { api } = useApi();
  const { profile } = useProfile(n.actor_id ?? undefined, { fresh: false });
  const look = LOOK[n.kind];
  const who = n.actor_id ? (profile?.display_name ?? "Someone") : "Loop";
  const text =
    n.kind === "report_decided"
      ? n.status === "action_taken"
        ? "We reviewed your report and took action. Thanks for keeping Loop safe."
        : "We reviewed your report and found no violation."
      : n.kind === "upload_rejected"
        ? n.status === "infected"
          ? "Your upload was blocked: our scan found harmful content in the file."
          : n.status === "too_long"
            ? "Your upload is longer than 10 minutes. Trim it and post it again."
            : n.status === "blocked"
              ? "Your upload can’t be published because it breaks Loop’s rules."
              : "Your upload couldn’t be processed. Try exporting it again as MP4 or WebM."
        : n.kind === "support_reply"
          ? n.status === "solved"
            ? "Support answered and marked your request solved. Reply if you still need help."
            : "Support replied to your request."
          : n.kind === "account_action"
            ? (ACCOUNT_TEXT[n.status] ?? "There’s an update on your account status.")
            : n.kind === "video_removed"
              ? `Your video was removed${n.status ? ` for ${n.status.toLowerCase()}` : ""}. You can appeal.`
              : n.kind === "appeal_decided"
                ? n.status === "overturned"
                  ? "We reviewed your appeal again and reversed our decision."
                  : "We reviewed your appeal again and kept our decision."
                : n.kind === "mention"
                  ? n.comment_id
                    ? "mentioned you in a comment."
                    : "mentioned you in a video."
                  : n.kind === "comment_gift"
                    ? `sent you a ${n.status || "gift"} for your comment.`
                    : look.text;
  const openVideo = (id: string, comments: boolean) =>
    api
      .GET("/videos/{video_id}", { params: { path: { video_id: id } } })
      .then(unwrap)
      .then((v) => {
        setWatchList([v], 0);
        router.push(comments ? { pathname: "/watch", params: { comments: "1" } } : "/watch");
      })
      .catch(() => undefined);
  const open = () =>
    (n.kind === "mention" || n.kind === "like" || n.kind === "comment" || n.kind === "comment_reply" || n.kind === "comment_gift" || n.kind === "new_post") && n.video_id
      ? void openVideo(n.video_id, !!n.comment_id)
      : n.kind === "support_reply" && n.ticket_id
      ? router.push({ pathname: "/support/[id]", params: { id: n.ticket_id } })
      : n.kind === "report_decided"
        ? router.push("/reports")
        : n.kind === "account_action" || n.kind === "video_removed" || n.kind === "appeal_decided"
          ? router.push("/account-status")
        : n.kind === "follow_request"
          ? router.push("/follow-requests")
        : n.actor_id && (n.kind === "follow" || n.kind === "follow_accepted")
          ? router.push({ pathname: "/u/[id]", params: { id: n.actor_id } })
          : router.push("/me");
  return (
    <View style={styles.row}>
      <Pressable style={[styles.row, { flex: 1 }]} onPress={open} accessibilityRole="button">
        <View>
          <Avatar name={who} src={profile?.photo_url} size={48} />
          <View style={[styles.kind, { backgroundColor: look.bg }]}>
            <Icon name={look.icon} size={11} tint={color.onAccent} />
          </View>
        </View>
        <Text style={styles.text}>
          <Text style={styles.name}>{who} </Text>
          {text} <Text style={styles.time}>{timeAgo(n.created_at)}</Text>
        </Text>
      </Pressable>
      {n.kind === "follow" && n.actor_id ? (
        <FollowButton id={n.actor_id} follow="Follow back" following="Friends" />
      ) : n.kind === "follow_request" ? (
        <SmallButton label="Review" tone="accent" onPress={open} />
      ) : n.video_id ? (
        <Tile style={styles.thumb} a11y={n.kind === "mention" || n.kind === "comment_reply" || n.kind === "comment_gift" || n.kind === "new_post" ? "The video" : "Your video"} onPress={open} />
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  chips: { gap: 8, paddingHorizontal: 14, paddingVertical: 8 },
  row: { flexDirection: "row", alignItems: "center", gap: 12, minHeight: 68 },
  kind: { position: "absolute", right: -2, bottom: -2, width: 18, height: 18, borderRadius: 9, alignItems: "center", justifyContent: "center", borderWidth: 2, borderColor: color.bg },
  text: { flex: 1, fontFamily: font.ui, fontSize: 13, lineHeight: 18, color: color.text2 },
  name: { fontFamily: font.uiBold, color: color.text },
  time: { color: color.muted },
  thumb: { width: 40, height: 52, borderRadius: 4 },
});
