import { router } from "expo-router";
import { useState } from "react";
import { Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { IconButton, goBack } from "../../components/kit";
import { Button, Screen } from "../../components/ui";
import { setCreation } from "../../lib/creation";
import { BACKGROUNDS, type Background } from "../../lib/edit";
import { font, radius } from "../../lib/theme";

// Text post composer (camera mode Text, ADR 0046): words on a colour. The
// media worker turns it into a short video (Noto Sans, Amharic included),
// so it plays in the feed like any other post. Edit can add stickers,
// captions and a sound.
const MAX = 300;

export default function TextPost() {
  const insets = useSafeAreaInsets();
  const [text, setText] = useState("");
  const [bg, setBg] = useState<Background>("night");
  const look = BACKGROUNDS[bg];
  return (
    <Screen style={{ backgroundColor: look.bg, paddingTop: insets.top }}>
      <View style={styles.top}>
        <IconButton icon="close" label="Close" onPress={() => goBack("/camera")} />
        <Text style={[styles.count, { color: look.fg }]}>
          {text.length}/{MAX}
        </Text>
      </View>
      <View style={styles.stage}>
        <TextInput
          style={[styles.input, { color: look.fg }]}
          value={text}
          onChangeText={setText}
          maxLength={MAX}
          multiline
          autoFocus
          placeholder="Tap to type"
          placeholderTextColor={look.fg + "99"}
          accessibilityLabel="Text post"
        />
      </View>
      <View style={[styles.bottom, { paddingBottom: Math.max(insets.bottom, 16) }]}>
        <View style={styles.swatches} accessibilityRole="radiogroup" accessibilityLabel="Background">
          {(Object.keys(BACKGROUNDS) as Background[]).map((k) => (
            <Pressable
              key={k}
              onPress={() => setBg(k)}
              accessibilityRole="radio"
              accessibilityLabel={k}
              accessibilityState={{ checked: bg === k }}
              style={[styles.swatch, { backgroundColor: BACKGROUNDS[k].bg }, bg === k && { borderColor: look.fg, borderWidth: 3 }]}
            />
          ))}
        </View>
        <Button
          label="Next"
          disabled={!text.trim()}
          onPress={() => {
            setCreation({ kind: "text", text: text.trim(), uri: null, edit: { background: bg }, remix: null });
            router.push("/edit");
          }}
        />
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  top: { flexDirection: "row", alignItems: "center", justifyContent: "space-between", paddingHorizontal: 10, height: 52 },
  count: { fontFamily: font.uiMedium, fontSize: 13, paddingRight: 8 },
  stage: { flex: 1, justifyContent: "center", paddingHorizontal: 28 },
  input: { fontFamily: font.uiBold, fontSize: 30, lineHeight: 38, textAlign: "center", minHeight: 120 },
  bottom: { paddingHorizontal: 16, gap: 14 },
  swatches: { flexDirection: "row", justifyContent: "center", gap: 12 },
  swatch: { width: 36, height: 36, borderRadius: radius.pill, borderWidth: 2, borderColor: "rgba(255,255,255,0.3)" },
});
