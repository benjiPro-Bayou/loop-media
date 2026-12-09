import type { CameraType } from "expo-camera";
import { router } from "expo-router";
import { useState } from "react";
import { Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { CameraStage } from "../../components/CameraStage";
import { Chip, Group, IconButton, Row, Tile, goBack } from "../../components/kit";
import { Button, Icon, Notice, Screen, type IconName } from "../../components/ui";
import { usePref } from "../../lib/prefs";
import { color, font, radius } from "../../lib/theme";

// Screen G1 Go LIVE setup. Streaming needs the live service (LIVE phase:
// ingest, transcode, chat, gifts on the coins ledger). Until then the
// setup is kept on this device and Go LIVE says the server can't stream
// yet. "Pin products" belongs to Shop and is out of the first release.
const WHO = ["Everyone", "Followers", "Friends"];

export default function GoLive() {
  const insets = useSafeAreaInsets();
  const [facing, setFacing] = useState<CameraType>("front");
  const [title, setTitle] = useState("");
  const [topic, setTopic] = usePref<string | null>("live.topic", null);
  const [who, setWho] = usePref("live.who", "Everyone");
  const [gifts, setGifts] = usePref("live.gifts", true);
  const [tried, setTried] = useState(false);
  const tools: { n: string; i: IconName; run?: () => void }[] = [
    { n: "Flip", i: "flip-camera-ios", run: () => setFacing((f) => (f === "front" ? "back" : "front")) },
    { n: "Enhance", i: "face-retouching-natural" },
    { n: "Effects", i: "auto-awesome" },
    { n: "Audio", i: "mic" },
  ];
  return (
    <Screen style={{ backgroundColor: "#000" }}>
      <CameraStage facing={facing} label="FRONT CAMERA PREVIEW">
        <View style={[styles.top, { paddingTop: insets.top + 6 }]}>
          <IconButton icon="close" label="Close" onPress={() => goBack()} />
          <IconButton icon="settings" label="LIVE settings" onPress={() => router.push("/settings/privacy")} />
        </View>
        <View style={[styles.tools, { top: insets.top + 60 }]}>
          {tools.map((t) => (
            <Pressable key={t.n} onPress={t.run} accessibilityRole="button" accessibilityLabel={t.n} style={styles.tool}>
              <Icon name={t.i} size={24} />
              <Text style={styles.toolText}>{t.n}</Text>
            </Pressable>
          ))}
        </View>
      </CameraStage>
      <View style={styles.panel}>
        <View style={styles.head}>
          <Tile style={styles.cover} a11y="Change cover">
            <Text style={styles.change}>Change</Text>
          </Tile>
          <View style={{ flex: 1, gap: 8 }}>
            <TextInput style={styles.title} value={title} onChangeText={setTitle} placeholder="Add a title" placeholderTextColor={color.muted} accessibilityLabel="LIVE title" maxLength={80} />
            <View style={{ flexDirection: "row", gap: 6 }}>
              {topic ? <Chip label={topic} onPress={() => setTopic(null)} /> : null}
              <Chip label="Topic" icon="add" onPress={() => setTopic(["DIY", "Cooking", "Gaming", "Music", "Chat"][Math.floor(Math.random() * 5)]!)} />
            </View>
          </View>
        </View>
        <Group>
          <Row icon="public" label="Who can watch" value={who} onPress={() => setWho(WHO[(WHO.indexOf(who) + 1) % WHO.length]!)} />
          <Row icon="admin-panel-settings" label="Moderators" value="None" />
          <Row icon="filter-alt" label="Comment filter" onPress={() => router.push("/settings/content")} />
          <Row icon="card-giftcard" label="Accept gifts" toggle={{ value: gifts, onChange: setGifts }} last />
        </Group>
        {tried ? <Notice title="LIVE isn’t available yet" detail="This server can’t stream yet. Your setup is saved for when it can." /> : null}
        <Button label="Go LIVE" icon="sensors" onPress={() => setTried(true)} style={{ backgroundColor: color.live }} />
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
    </Screen>
  );
}

const styles = StyleSheet.create({
  top: { position: "absolute", left: 0, right: 0, top: 0, flexDirection: "row", justifyContent: "space-between", paddingHorizontal: 10 },
  tools: { position: "absolute", right: 10, gap: 12, alignItems: "center" },
  tool: { alignItems: "center", gap: 2, minWidth: 48, minHeight: 44 },
  toolText: { fontFamily: font.uiMedium, fontSize: 10, color: color.text },
  panel: { backgroundColor: color.surface, borderTopLeftRadius: 18, borderTopRightRadius: 18, padding: 12, gap: 10, marginTop: -18 },
  head: { flexDirection: "row", gap: 12, alignItems: "center" },
  cover: { width: 64, height: 80, borderRadius: radius.sm },
  change: { fontFamily: font.uiBold, fontSize: 10, color: color.text, backgroundColor: "rgba(15,14,13,0.7)", textAlign: "center", paddingVertical: 3 },
  title: { fontFamily: font.uiBold, fontSize: 15, color: color.text, minHeight: 36 },
  modes: { flexDirection: "row", justifyContent: "center", gap: 22, paddingTop: 4 },
  mode: { fontFamily: font.uiBold, fontSize: 12, color: color.muted, letterSpacing: 0.5 },
});
