import { useCameraPermissions, useMicrophonePermissions } from "expo-camera";
import { requireNativeView, requireOptionalNativeModule } from "expo";
import { forwardRef, useImperativeHandle, useMemo, useRef, type ComponentType } from "react";
import { StyleSheet, Text, View, type NativeSyntheticEvent, type ViewProps } from "react-native";
import { liveLook } from "../lib/lookShader";
import { color } from "../lib/theme";
import type { LiveHandle, LiveStageProps, LiveState } from "./LiveStage";
import { Button } from "./ui";

export type { LiveHandle, LiveStageProps, LiveState } from "./LiveStage";

// Go LIVE from the phone (ADR 0020 phase 2, ADR 0039). The native LoopLive
// view (modules/loop-live) runs the camera through the look shader on the
// GPU, shows it, and once publish() is called encodes that same picture
// (H.264 + AAC) and streams it over RTMPS: viewers see what the creator
// sees, face slimming included. Asks for camera and microphone first.

type NativeProps = ViewProps & {
  facing: "front" | "back";
  muted: boolean;
  look: ReturnType<typeof liveLook>;
  onStatus: (e: NativeSyntheticEvent<{ state: LiveState; detail: string }>) => void;
};
type NativeRef = { publish(url: string, key: string): Promise<void>; stop(): Promise<void> };

export const liveFromPhone = requireOptionalNativeModule("LoopLive") != null;
const NativeLive = liveFromPhone ? requireNativeView<NativeProps>("LoopLive") : null;

export const LiveStage = forwardRef<LiveHandle, LiveStageProps>(function LiveStage({ facing, look, muted, label, style, children, onStatus }, ref) {
  const [cam, askCam] = useCameraPermissions();
  const [mic, askMic] = useMicrophonePermissions();
  const allowed = !!cam?.granted && !!mic?.granted;
  const native = useRef<NativeRef | null>(null);
  useImperativeHandle(ref, () => ({
    async publish(url, key) {
      if (!native.current) throw new Error("The LIVE camera isn't ready");
      await native.current.publish(url, key);
    },
    async stop() {
      await native.current?.stop();
    },
  }), []);
  const spec = useMemo(() => liveLook(look ?? {}), [look]);
  const Native = NativeLive as unknown as ComponentType<NativeProps & { ref: typeof native }> | null;
  return (
    <View style={[styles.stage, style]}>
      {allowed && Native ? (
        <Native ref={native} style={StyleSheet.absoluteFill} facing={facing} muted={!!muted} look={spec} onStatus={(e) => onStatus?.(e.nativeEvent.state, e.nativeEvent.detail)} />
      ) : (
        <View style={styles.placeholder}>
          <Text style={styles.label}>{label}</Text>
          {cam && (!cam.granted || (mic && !mic.granted)) ? (
            <Button
              label={cam.canAskAgain === false ? "Camera access is off in Settings" : "Allow camera and microphone"}
              variant="secondary"
              icon="photo-camera"
              disabled={cam.canAskAgain === false}
              onPress={() => void askCam().then(() => askMic())}
            />
          ) : null}
        </View>
      )}
      {children}
    </View>
  );
});

const styles = StyleSheet.create({
  stage: { flex: 1, backgroundColor: color.surface, overflow: "hidden" },
  placeholder: { flex: 1, alignItems: "center", justifyContent: "center", gap: 18, padding: 24 },
  label: { fontFamily: "monospace", fontSize: 10, letterSpacing: 2, color: color.muted },
});
