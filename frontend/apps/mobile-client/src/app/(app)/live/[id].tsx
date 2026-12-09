import { router } from "expo-router";
import { useState } from "react";
import { Pressable, ScrollView, Share, StyleSheet, Text, TextInput, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Empty, Header, IconButton, PreviewTag, SmallButton, goBack, kit } from "../../../components/kit";
import { Avatar, Button, Icon, Screen } from "../../../components/ui";
import { useEngagement } from "../../../lib/engagement";
import { gifts, liveChat, preview } from "../../../lib/preview";
import { color, font, radius } from "../../../lib/theme";

// Screen 18 LIVE viewer: stream, host bar, chat, likes and gifts. The live
// service and the coins ledger arrive in the LIVE phase; test builds show
// the design's sample room and keep chat on screen.
export default function Live() {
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
  stream: { ...StyleSheet.absoluteFill, backgroundColor: color.surface, alignItems: "center", justifyContent: "center" },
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
  inputRow: { flexDirection: "row", alignItems: "center", gap: 4 },
  input: { flex: 1, minHeight: 42, backgroundColor: "rgba(34,33,31,0.9)", borderRadius: radius.pill, paddingHorizontal: 14, color: color.text, fontFamily: font.ui, fontSize: 14 },
  gift: { alignItems: "center", width: 68, paddingVertical: 6, borderRadius: radius.md },
  giftName: { fontFamily: font.uiBold, fontSize: 11, color: color.text },
  giftPrice: { fontFamily: font.ui, fontSize: 10, color: color.muted },
});
