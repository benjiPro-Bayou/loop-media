import { useVideoPlayer, VideoView } from "expo-video";
import { StyleSheet, type StyleProp, type ViewStyle } from "react-native";
import type { Look } from "../lib/look";

// Web build: plays the clip as recorded. The look previews in the phone
// app; the server still bakes it into the published video (ADR 0039).
export function LookVideo({ uri, style }: { uri: string; look: Look; style?: StyleProp<ViewStyle> }) {
  const player = useVideoPlayer(uri, (p) => {
    p.loop = true;
    p.play();
  });
  return <VideoView player={player} style={[StyleSheet.absoluteFill, style]} contentFit="cover" nativeControls={false} />;
}
