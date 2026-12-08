import { Text, type StyleProp, type TextStyle } from "react-native";
import { captionParts } from "../lib/format";
import { color, font } from "../lib/theme";

/** Caption text with #hashtags in bold (feed) or accent (composer). */
export function Caption({ text, style, tags = "bold", numberOfLines }: { text: string; style?: StyleProp<TextStyle>; tags?: "bold" | "accent"; numberOfLines?: number }) {
  return (
    <Text style={style} numberOfLines={numberOfLines}>
      {captionParts(text).map((p, i) =>
        p.tag ? (
          <Text key={i} style={tags === "bold" ? { fontFamily: font.uiBold } : { color: color.accent }}>
            {p.text}
          </Text>
        ) : (
          p.text
        ),
      )}
    </Text>
  );
}
