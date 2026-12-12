import { FilterMode, MipmapMode, Skia, TileMode } from "@shopify/react-native-skia";
import { useCameraPermissions, useMicrophonePermissions, type CameraType } from "expo-camera";
import { useFocusEffect } from "expo-router";
import { forwardRef, useCallback, useEffect, useImperativeHandle, useRef, useState, type ReactNode } from "react";
import { AppState, StyleSheet, Text, View, type StyleProp, type ViewStyle } from "react-native";
import { useSharedValue } from "react-native-reanimated";
import { useVideoOutput, type Frame, type Recorder } from "react-native-vision-camera";
import { SkiaCamera, type SkiaOnFrameState } from "react-native-vision-camera-skia";
import type { Look } from "../lib/look";
import { LOOK_SKSL, lookParams, lookUniforms } from "../lib/lookShader";
import { color } from "../lib/theme";
import { Button } from "./ui";

/** What Create and Duet use to record from the stage. */
export interface CameraHandle {
  /** Records until stop() or maxDuration (seconds); resolves with a file:// URI. */
  record(opts: { maxDuration: number }): Promise<string | null>;
  stop(): void;
}

// One compiled shader for every camera on screen (ADR 0039).
const effect = Skia.RuntimeEffect.Make(LOOK_SKSL);

// Camera preview shared by Create, Duet and Go LIVE (ADR 0039). Frames
// come from VisionCamera into a Skia canvas, where the look shader draws
// the chosen filter, beauty and effect live. The recorder writes the
// plain camera video; the upload carries the look and the media worker
// bakes the same look into the published video. Asks for camera and
// microphone access first and shows the design's placeholder without it.
export const CameraStage = forwardRef<CameraHandle, { facing: CameraType; torch?: boolean; mute?: boolean; look?: Look; label: string; style?: StyleProp<ViewStyle>; children?: ReactNode; onReady?: () => void }>(
  function CameraStage({ facing, torch, mute, look, label, style, children, onReady }, ref) {
    const [cam, askCam] = useCameraPermissions();
    const [mic, askMic] = useMicrophonePermissions();
    const allowed = !!cam?.granted && !!mic?.granted;
    const [focused, setFocused] = useState(true);
    const [foreground, setForeground] = useState(AppState.currentState === "active");
    useFocusEffect(
      useCallback(() => {
        setFocused(true);
        return () => setFocused(false);
      }, []),
    );
    useEffect(() => {
      const sub = AppState.addEventListener("change", (s) => setForeground(s === "active"));
      return () => sub.remove();
    }, []);

    const video = useVideoOutput({ enableAudio: !mute });
    const recorder = useRef<Recorder | null>(null);
    useImperativeHandle(ref, () => ({
      async record({ maxDuration }) {
        const rec = await video.createRecorder({ maxDuration });
        recorder.current = rec;
        try {
          return await new Promise<string>((resolve, reject) => {
            rec.startRecording((path) => resolve(path.startsWith("file://") ? path : `file://${path}`), reject).catch(reject);
          });
        } finally {
          recorder.current = null;
        }
      },
      stop() {
        void recorder.current?.stopRecording().catch(() => undefined);
      },
    }), [video]);

    const params = useSharedValue(lookParams(look ?? {}));
    useEffect(() => {
      params.value = lookParams(look ?? {});
    }, [look, params]);

    const onFrame = useCallback(
      (frame: Frame, render: (draw: (s: SkiaOnFrameState) => void) => void) => {
        "worklet";
        const p = params.value;
        const sideways = frame.orientation === "left" || frame.orientation === "right";
        render(({ canvas, frameTexture }) => {
          if (p.neutral || !effect) {
            canvas.drawImage(frameTexture, 0, 0);
            return;
          }
          const w = frameTexture.width();
          const h = frameTexture.height();
          const child = frameTexture.makeShaderOptions(TileMode.Clamp, TileMode.Clamp, FilterMode.Linear, MipmapMode.None);
          const paint = Skia.Paint();
          paint.setShader(effect.makeShaderWithChildren(lookUniforms(p, w, h, sideways ? 0 : 1, sideways ? 1 : 0, Date.now() / 1000), [child]));
          canvas.drawRect(Skia.XYWHRect(0, 0, w, h), paint);
        });
        frame.dispose();
      },
      [params],
    );

    return (
      <View style={[styles.stage, style]}>
        {allowed ? (
          <SkiaCamera
            style={StyleSheet.absoluteFill}
            device={facing}
            isActive={focused && foreground}
            outputs={[video]}
            torchMode={torch ? "on" : "off"}
            enablePreviewSizedOutputBuffers
            onFrame={onFrame}
            onStarted={onReady}
          />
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
  },
);

const styles = StyleSheet.create({
  stage: { flex: 1, backgroundColor: color.surface, overflow: "hidden" },
  placeholder: { flex: 1, alignItems: "center", justifyContent: "center", gap: 18, padding: 24 },
  label: { fontFamily: "monospace", fontSize: 10, letterSpacing: 2, color: color.muted },
});
