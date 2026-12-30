import { useEvent } from "expo";
import { router, useLocalSearchParams } from "expo-router";
import { useVideoPlayer, VideoView } from "expo-video";
import { useEffect, useRef, useState, type ComponentRef } from "react";
import { Pressable, ScrollView, Share, StyleSheet, Text, TextInput, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Empty, Header, IconButton, PreviewTag, SmallButton, goBack, kit } from "../../../components/kit";
import { BattleBar } from "../../../components/Battle";
import { PinnedProduct } from "../../../components/PinnedProduct";
import { Avatar, Button, Icon, Screen } from "../../../components/ui";
import { useApi } from "../../../lib/api";
import { sides, useBattle } from "../../../lib/battle";
import { useEngagement } from "../../../lib/engagement";
import { GIFT_TINT, giftIcon, useGifts, useSendGift, useWallet, type Gift } from "../../../lib/coins";
import { useLiveChat, useLiveStream, useLiveStreams, type LiveChat } from "../../../lib/live";
import { gifts, liveChat, preview } from "../../../lib/preview";
import { streamSource } from "../../../lib/videoSource";
import { color, font, radius } from "../../../lib/theme";
import { compact, useProfile } from "../../../lib/videos";

// Screen 18 LIVE viewer (ADR 0020): the LL-HLS stream, host bar with
// follow, viewer count, chat (polled) and share. "now" opens the stream
// with the most viewers. Viewers send gifts from the gift bar with their
// coins (ADR 0035); gifts show in the chat for everyone. The host can pin
// one of their products (ADR 0038), shown above the chat.
export default function Live() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const { items, loading } = useLiveStreams(id === "now");
  if (id === "preview" || (id === "now" && !loading && items.length === 0 && preview)) return <SampleRoom />;
  if (id === "now") {
    const top = [...items].sort((a, b) => b.viewers - a.viewers)[0];
    if (top) return <Room key={top.id} id={top.id} />;
    return (
      <Screen>
        <Header title="LIVE" />
        <Empty icon="sensors" title={loading ? "Looking for LIVE streams…" : "No one is LIVE right now"} detail={loading ? undefined : "Check back soon, or go LIVE yourself."}>
          {loading ? null : <Button label="Go LIVE" icon="sensors" onPress={() => router.replace("/go-live")} />}
        </Empty>
      </Screen>
    );
  }
  return <Room key={id} id={id} />;
}

function Room({ id }: { id: string }) {
  const insets = useSafeAreaInsets();
  const { me } = useApi();
  const eng = useEngagement();
  const { stream, missing, followersOnly } = useLiveStream(id, true);
  const live = stream?.status === "live";
  const { items: chat, send } = useLiveChat(id, live);
  // LIVE battle (ADR 0058): both hosts side by side while it runs.
  const { battle } = useBattle(id, live);
  const opponentURL = battle?.status === "active" ? sides(battle, id).theirs.hls_url : undefined;
  const { profile } = useProfile(stream?.creator_id);
  const [draft, setDraft] = useState("");
  const [error, setError] = useState<string | null>(null);
  const scroll = useRef<ComponentRef<typeof ScrollView>>(null);
  const viewing = live && !!me && stream?.creator_id !== me.id;
  const gifts = useGifts(viewing);
  const wallet = useWallet(viewing);
  const sendGift = useSendGift(id);
  const [sending, setSending] = useState<string | null>(null);
  const [balance, setBalance] = useState<number | null>(null);
  const coins = balance ?? wallet.coins;
  if (followersOnly && !stream) {
    return (
      <Screen>
        <Header title="LIVE" />
        <Empty icon="group" title="For followers only" detail="Follow this creator to watch their LIVE." />
      </Screen>
    );
  }
  if (missing) {
    return (
      <Screen>
        <Header title="LIVE" />
        <Empty icon="sensors-off" title="This LIVE isn’t available" detail="It may have ended or never started." />
      </Screen>
    );
  }
  const handle = profile?.handle ?? "";
  const mine = !!me && stream?.creator_id === me.id;
  const following = stream ? eng.followState(stream.creator_id) !== "none" : false;
  const give = async (g: Gift) => {
    if (coins !== null && coins < g.coins) {
      router.push("/coins");
      return;
    }
    setSending(g.id);
    setError(null);
    const r = await sendGift(g);
    setSending(null);
    if (r.error) setError(r.error);
    else if (r.balance !== undefined) setBalance(r.balance);
  };
  const say = async () => {
    const t = draft.trim();
    if (!t) return;
    setDraft("");
    setError(await send(t));
  };
  return (
    <Screen>
      <View style={styles.stream}>
        {live && stream.playback && opponentURL ? (
          <View style={styles.split}>
            <View style={styles.half}>
              <LivePlayer url={stream.playback.hls_url} />
            </View>
            <View style={styles.half}>
              <LivePlayer url={opponentURL} />
            </View>
          </View>
        ) : live && stream.playback ? (
          <LivePlayer url={stream.playback.hls_url} />
        ) : (
          <Text style={kit.overlayLabel}>{stream ? "LIVE HAS ENDED" : "CONNECTING…"}</Text>
        )}
        {live && stream.reconnecting ? (
          <View style={styles.reconnecting} accessibilityLiveRegion="polite">
            <Text style={kit.overlayLabel}>THE HOST'S CONNECTION DROPPED. RECONNECTING…</Text>
          </View>
        ) : null}
      </View>
      {battle && (battle.status === "active" || battle.status === "ended") ? (
        <View style={[styles.battle, { top: insets.top + 60 }]}>
          <BattleBar battle={battle} streamId={id} />
        </View>
      ) : null}
      <View style={[styles.top, { paddingTop: insets.top + 6 }]}>
        <Pressable style={styles.host} onPress={() => stream && router.push(`/u/${stream.creator_id}`)} accessibilityRole="button" accessibilityLabel={handle ? `@${handle}` : "Host"}>
          <Avatar name={profile?.display_name ?? "?"} src={profile?.photo_url} size={34} />
          <View style={{ maxWidth: 150 }}>
            <Text style={styles.hostName} numberOfLines={1}>
              {handle || " "}
            </Text>
            <Text style={styles.hostSub} numberOfLines={1}>
              {profile ? `${compact(profile.likes_count)} likes` : " "}
            </Text>
          </View>
          {stream && !mine && !following ? <SmallButton label="Follow" tone="coral" onPress={() => void eng.toggle("follow", stream.creator_id, true)} style={{ minHeight: 30 }} /> : null}
        </Pressable>
        <View style={{ flexDirection: "row", alignItems: "center", gap: 4 }}>
          {live ? (
            <View style={styles.viewers} accessibilityLabel={`${stream.viewers} watching`}>
              <Icon name="visibility" size={14} />
              <Text style={styles.viewersText}>{compact(stream.viewers)}</Text>
            </View>
          ) : null}
          <IconButton icon="close" label="Close" onPress={() => goBack()} />
        </View>
      </View>
      {stream ? (
        <View style={[styles.tags, { top: insets.top + 56 }]}>
          <View style={[styles.tag, { maxWidth: 220 }]}>
            <Text style={styles.tagText} numberOfLines={1}>
              {stream.title}
            </Text>
          </View>
          {stream.topic ? (
            <View style={styles.tag}>
              <Text style={styles.tagText}>{stream.topic}</Text>
            </View>
          ) : null}
        </View>
      ) : null}
      <View style={[styles.bottom, { paddingBottom: Math.max(insets.bottom, 10) }]}>
        {live ? <PinnedProduct target="streams" id={id} mine={mine} pollMs={30_000} /> : null}
        <ScrollView ref={scroll} style={{ maxHeight: 200 }} contentContainerStyle={{ gap: 6 }} onContentSizeChange={() => scroll.current?.scrollToEnd({ animated: true })}>
          {chat.map((c) => (
            <ChatLine key={c.id} author={c.author_id} body={c.body} gift={c.gift} />
          ))}
        </ScrollView>
        {error ? <Text style={styles.chatError}>{error}</Text> : null}
        {live ? (
          <View style={styles.inputRow}>
            <TextInput style={styles.input} value={draft} onChangeText={setDraft} onSubmitEditing={() => void say()} placeholder="Say something…" placeholderTextColor={color.muted} accessibilityLabel="Say something" maxLength={200} returnKeyType="send" />
            <IconButton icon="send" label="Send" onPress={() => void say()} />
            <IconButton icon="reply" label="Share" onPress={() => void Share.share({ message: `Watch ${handle ? `@${handle}` : "this"} LIVE on Loop` }).catch(() => undefined)} />
          </View>
        ) : stream ? (
          <Button label="Back to feed" variant="secondary" onPress={() => goBack()} />
        ) : null}
        {viewing && gifts.length ? (
          <View style={styles.giftBar}>
            <Pressable style={styles.coins} onPress={() => router.push("/coins")} accessibilityRole="button" accessibilityLabel={`${coins ?? 0} coins. Get coins`}>
              <Icon name="monetization-on" size={16} tint={color.accent} />
              <Text style={styles.coinsText}>{coins === null ? "—" : compact(coins)}</Text>
              <Icon name="add" size={14} />
            </Pressable>
            <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={{ gap: 6 }}>
              {gifts.map((g) => (
                <Pressable
                  key={g.id}
                  style={[styles.gift, sending === g.id && { backgroundColor: "#252321" }]}
                  disabled={!!sending}
                  onPress={() => void give(g)}
                  accessibilityRole="button"
                  accessibilityLabel={`Send ${g.name}, ${g.coins} ${g.coins === 1 ? "coin" : "coins"}`}
                >
                  <Icon name={giftIcon(g.icon)} size={28} tint={GIFT_TINT[g.name] ?? color.text} />
                  <Text style={styles.giftName}>{g.name}</Text>
                  <Text style={styles.giftPrice}>{g.coins} coins</Text>
                </Pressable>
              ))}
            </ScrollView>
          </View>
        ) : null}
      </View>
    </Screen>
  );
}

function ChatLine({ author, body, gift }: { author: string; body: string; gift?: LiveChat["gift"] }) {
  const { profile } = useProfile(author, { fresh: false });
  if (gift) {
    return (
      <View style={[styles.giftBanner, { flexDirection: "row", alignItems: "center", gap: 6 }]}>
        <Icon name={giftIcon(gift.icon)} size={16} tint={color.text} />
        <Text style={styles.giftText}>
          <Text style={{ fontFamily: font.uiBold }}>{profile?.handle ?? "viewer"}</Text> {body}
        </Text>
      </View>
    );
  }
  return (
    <View style={styles.msg}>
      <Text style={styles.msgText}>
        <Text style={{ fontFamily: font.uiBold, color: color.text2 }}>{profile?.handle ?? "viewer"} </Text>
        {body}
      </Text>
    </View>
  );
}

function LivePlayer({ url }: { url: string }) {
  const player = useVideoPlayer(streamSource(url), (p) => p.play());
  const { status } = useEvent(player, "statusChange", { status: player.status });
  useEffect(() => () => player.pause(), [player]);
  return (
    <>
      <VideoView player={player} style={StyleSheet.absoluteFill} contentFit="cover" nativeControls={false} accessibilityLabel="LIVE video" />
      {status === "error" ? <Text style={kit.overlayLabel}>THIS STREAM COULD NOT BE PLAYED</Text> : null}
    </>
  );
}

/** The design's sample room (test builds only, PREVIEW tag). */
function SampleRoom() {
  const insets = useSafeAreaInsets();
  const eng = useEngagement();
  const [chat, setChat] = useState(liveChat);
  const [draft, setDraft] = useState("");
  const [gift, setGift] = useState<string | null>(null);
  if (!preview) {
    return (
      <Screen>
        <Header title="LIVE" />
        <Empty icon="sensors" title="No one is LIVE right now" detail="LIVE streams show up here once this server has LIVE turned on.">
          <Button label="Back to feed" variant="secondary" onPress={() => goBack()} />
        </Empty>
      </Screen>
    );
  }
  const following = eng.has("follow", "kai.builds");
  const send = () => {
    const t = draft.trim();
    if (!t) return;
    setChat((c) => [...c, { n: "you", t }]);
    setDraft("");
  };
  return (
    <Screen>
      <View style={styles.stream}>
        <Text style={kit.overlayLabel}>LIVE STREAM</Text>
      </View>
      <View style={[styles.top, { paddingTop: insets.top + 6 }]}>
        <View style={styles.host}>
          <Avatar name="kai builds" size={34} />
          <View>
            <Text style={styles.hostName}>kai.builds</Text>
            <Text style={styles.hostSub}>12.4K likes</Text>
          </View>
          {!following ? <SmallButton label="Follow" tone="coral" onPress={() => void eng.toggle("follow", "kai.builds", true)} style={{ minHeight: 30 }} /> : null}
        </View>
        <View style={{ flexDirection: "row", alignItems: "center", gap: 4 }}>
          <View style={styles.viewers}>
            <Icon name="visibility" size={14} />
            <Text style={styles.viewersText}>3.2K</Text>
          </View>
          <IconButton icon="close" label="Close" onPress={() => goBack()} />
        </View>
      </View>
      <View style={[styles.tags, { top: insets.top + 56 }]}>
        <View style={styles.tag}>
          <Text style={styles.tagText}>Weekly rank #14</Text>
        </View>
        <Pressable style={styles.tag} onPress={() => router.push("/discover")} accessibilityRole="button">
          <Text style={styles.tagText}>Explore</Text>
        </Pressable>
        <PreviewTag />
      </View>
      <View style={styles.bottom}>
        {gift ? (
          <View style={styles.giftBanner}>
            <Text style={styles.giftText}>
              <Text style={{ fontFamily: font.uiBold }}>you</Text> sent {gift}
            </Text>
          </View>
        ) : null}
        <ScrollView style={{ maxHeight: 160 }} contentContainerStyle={{ gap: 6 }}>
          {chat.map((c, i) => (
            <View key={i} style={styles.msg}>
              <Text style={styles.msgText}>
                <Text style={{ fontFamily: font.uiBold, color: color.text2 }}>{c.n} </Text>
                {c.t}
              </Text>
            </View>
          ))}
        </ScrollView>
        <View style={styles.inputRow}>
          <TextInput style={styles.input} value={draft} onChangeText={setDraft} onSubmitEditing={send} placeholder="Say something…" placeholderTextColor={color.muted} accessibilityLabel="Say something" maxLength={150} returnKeyType="send" />
          <IconButton icon="favorite-border" label="Like" />
          <IconButton icon="reply" label="Share" onPress={() => void Share.share({ message: "Watch kai.builds LIVE on Loop" }).catch(() => undefined)} />
        </View>
        <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={{ gap: 6, paddingBottom: Math.max(insets.bottom, 8) }}>
          {gifts.map((g) => (
            <Pressable key={g.n} style={[styles.gift, gift === g.n && { backgroundColor: "#252321" }]} onPress={() => setGift(g.n)} accessibilityRole="button">
              <Icon name={g.i} size={28} tint={g.c} />
              <Text style={styles.giftName}>{g.n}</Text>
              <Text style={styles.giftPrice}>{g.p ? `${g.p} coins` : "—"}</Text>
            </Pressable>
          ))}
        </ScrollView>
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  reconnecting: { position: "absolute", left: 0, right: 0, top: "45%", alignItems: "center", padding: 12, backgroundColor: "rgba(15,14,13,0.7)" },
  stream: { ...StyleSheet.absoluteFill, backgroundColor: color.surface, alignItems: "center", justifyContent: "center" },
  split: { ...StyleSheet.absoluteFill, flexDirection: "row", top: "18%", bottom: "38%" },
  half: { flex: 1, overflow: "hidden", alignItems: "center", justifyContent: "center" },
  battle: { position: "absolute", left: 12, right: 12 },
  top: { position: "absolute", left: 0, right: 0, top: 0, flexDirection: "row", justifyContent: "space-between", alignItems: "center", paddingHorizontal: 10 },
  host: { flexDirection: "row", alignItems: "center", gap: 8, backgroundColor: "rgba(15,14,13,0.6)", borderRadius: radius.pill, padding: 4, paddingRight: 6 },
  hostName: { fontFamily: font.uiBold, fontSize: 13, color: color.text },
  hostSub: { fontFamily: font.ui, fontSize: 10, color: color.text2 },
  viewers: { flexDirection: "row", alignItems: "center", gap: 4, backgroundColor: "rgba(15,14,13,0.6)", borderRadius: radius.pill, paddingHorizontal: 10, minHeight: 28 },
  viewersText: { fontFamily: font.uiBold, fontSize: 12, color: color.text },
  tags: { position: "absolute", left: 10, flexDirection: "row", gap: 6, alignItems: "center" },
  tag: { backgroundColor: "rgba(15,14,13,0.6)", borderRadius: radius.pill, paddingHorizontal: 10, minHeight: 26, justifyContent: "center" },
  tagText: { fontFamily: font.uiBold, fontSize: 11, color: color.text },
  bottom: { position: "absolute", left: 0, right: 0, bottom: 0, padding: 10, gap: 8 },
  giftBanner: { alignSelf: "flex-start", backgroundColor: color.live, borderRadius: radius.pill, paddingHorizontal: 12, paddingVertical: 6 },
  giftText: { fontFamily: font.ui, fontSize: 12, color: color.text },
  msg: { alignSelf: "flex-start", backgroundColor: "rgba(15,14,13,0.55)", borderRadius: radius.md, paddingHorizontal: 10, paddingVertical: 5, maxWidth: "85%" },
  msgText: { fontFamily: font.ui, fontSize: 12, color: color.text },
  chatError: { fontFamily: font.uiMedium, fontSize: 12, color: color.live },
  inputRow: { flexDirection: "row", alignItems: "center", gap: 4 },
  input: { flex: 1, minHeight: 42, backgroundColor: "rgba(34,33,31,0.9)", borderRadius: radius.pill, paddingHorizontal: 14, color: color.text, fontFamily: font.ui, fontSize: 14 },
  giftBar: { flexDirection: "row", alignItems: "center", gap: 6 },
  coins: { flexDirection: "row", alignItems: "center", gap: 4, backgroundColor: "rgba(15,14,13,0.6)", borderRadius: radius.pill, paddingHorizontal: 10, minHeight: 36 },
  coinsText: { fontFamily: font.uiBold, fontSize: 12, color: color.text },
  gift: { alignItems: "center", width: 68, paddingVertical: 6, borderRadius: radius.md },
  giftName: { fontFamily: font.uiBold, fontSize: 11, color: color.text },
  giftPrice: { fontFamily: font.ui, fontSize: 10, color: color.muted },
});
