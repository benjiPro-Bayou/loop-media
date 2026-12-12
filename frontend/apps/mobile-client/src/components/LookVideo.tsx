import { Canvas, FilterMode, MipmapMode, Picture, Skia, TileMode, useVideo } from "@shopify/react-native-skia";
import { useEffect, useState } from "react";
import { StyleSheet, View, type StyleProp, type ViewStyle } from "react-native";
import { useDerivedValue, useSharedValue } from "react-native-reanimated";
import type { Look } from "../lib/look";
import { LOOK_SKSL, lookParams, lookUniforms } from "../lib/lookShader";

const effect = Skia.RuntimeEffect.Make(LOOK_SKSL);

// Plays a clip with the camera look applied live (Edit screen, ADR 0039):
// Skia decodes the frames and the same shader as the camera draws them,
// filling the view like contentFit="cover". The published video gets the
// look from the media worker.
export function LookVideo({ uri, look, style }: { uri: string; look: Look; style?: StyleProp<ViewStyle> }) {
  const { currentFrame, rotation } = useVideo(uri, { looping: true, volume: 1 });
  const [box, setBox] = useState({ width: 0, height: 0 });
  const params = useSharedValue(lookParams(look));
  useEffect(() => {
    params.value = lookParams(look);
  }, [look, params]);

  const picture = useDerivedValue(() => {
    const rec = Skia.PictureRecorder();
    const canvas = rec.beginRecording(Skia.XYWHRect(0, 0, box.width, box.height));
    const img = currentFrame.value;
    if (img && box.width > 0) {
      const w = img.width();
      const h = img.height();
      const sideways = rotation === 90 || rotation === 270;
      const dw = sideways ? h : w;
      const dh = sideways ? w : h;
      const scale = Math.max(box.width / dw, box.height / dh);
      canvas.save();
      canvas.translate(box.width / 2, box.height / 2);
      canvas.scale(scale, scale);
      canvas.rotate(rotation, 0, 0);
      canvas.translate(-w / 2, -h / 2);
      const p = params.value;
      const paint = Skia.Paint();
      const child = img.makeShaderOptions(TileMode.Clamp, TileMode.Clamp, FilterMode.Linear, MipmapMode.None);
      if (p.neutral || !effect) paint.setShader(child);
      else paint.setShader(effect.makeShaderWithChildren(lookUniforms(p, w, h, sideways ? 0 : 1, sideways ? 1 : 0, Date.now() / 1000), [child]));
      canvas.drawRect(Skia.XYWHRect(0, 0, w, h), paint);
      canvas.restore();
    }
    return rec.finishRecordingAsPicture();
  });

  return (
    <View style={[StyleSheet.absoluteFill, style]} onLayout={(e) => setBox({ width: e.nativeEvent.layout.width, height: e.nativeEvent.layout.height })}>
      <Canvas style={StyleSheet.absoluteFill}>
        <Picture picture={picture} />
      </Canvas>
    </View>
  );
}
