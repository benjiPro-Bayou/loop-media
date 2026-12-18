import { FilterMode, MipmapMode, Skia, TileMode } from "@shopify/react-native-skia";
import { useCameraPermissions, useMicrophonePermissions, type CameraType } from "expo-camera";
import { useFocusEffect } from "expo-router";
import { forwardRef, useCallback, useEffect, useImperativeHandle, useMemo, useRef, useState, type ReactNode } from "react";
import { AppState, StyleSheet, Text, View, type StyleProp, type ViewStyle } from "react-native";
import { useSharedValue } from "react-native-reanimated";
import { useAsyncRunner, useVideoOutput, type Frame, type Recorder } from "react-native-vision-camera";
import { useFaceDetector, type FaceDetectorOptions } from "react-native-vision-camera-face-detector";
import { SkiaCamera, type SkiaOnFrameState } from "react-native-vision-camera-skia";
import { createSynchronizable } from "react-native-worklets";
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
// Face slimming and AR masks: while one is on, ML Kit finds faces on a background
// worklet (one frame at a time, never blocking the preview) and the
// shader slims them; the tracking smooths faces like the server does.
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

    const detectorOptions = useMemo<FaceDetectorOptions>(() => ({ performanceMode: "fast", runLandmarks: true, minFaceSize: 0.15, cameraFacing: facing === "front" ? "front" : "back" }), [facing]);
    const detector = useFaceDetector(detectorOptions);
    const runner = useAsyncRunner();
    // Tracked faces in ML Kit's upright image: [frameW, frameH, then per
    // face cx, cy, width, downX, downY, missed].
    const faces = useMemo(() => createSynchronizable<number[]>([]), []);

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
          // The canvas maps frame pixels to the upright output (slimming,
          // animated effects and masks work in display pixels); ML Kit
          // reports faces upright and never mirrored.
          const m = canvas.getTotalMatrix().get();
          const toDisplay = [m[0]!, m[1]!, m[2]!, m[3]!, m[4]!, m[5]!];
          let list: number[] = [];
          if (p.faces) {
            const outW = sideways ? h : w;
            const outH = sideways ? w : h;
            const t = faces.getDirty();
            if (t.length > 2 && t[0]! > 0 && t[1]! > 0) {
              const sx = outW / t[0]!;
              const sy = outH / t[1]!;
              for (let i = 2; i + 6 <= t.length && list.length < 10; i += 6) {
                let cx = t[i]! * sx;
                let dx = t[i + 3]!;
                if (frame.isMirrored) {
                  cx = outW - cx;
                  dx = -dx;
                }
                list.push(cx, t[i + 1]! * sy, t[i + 2]! * sx, dx, t[i + 4]!);
              }
            }
          }
          const child = frameTexture.makeShaderOptions(TileMode.Clamp, TileMode.Clamp, FilterMode.Linear, MipmapMode.None);
          const paint = Skia.Paint();
          paint.setShader(effect.makeShaderWithChildren(lookUniforms(p, w, h, sideways ? 0 : 1, sideways ? 1 : 0, Date.now() / 1000, toDisplay, list), [child]));
          canvas.drawRect(Skia.XYWHRect(0, 0, w, h), paint);
        });
        if (p.faces && runner.runAsync(() => {
          "worklet";
          try {
            trackFaces(faces, detector.detectFaces(frame));
          } catch {
            // A failed detection keeps the last faces.
          } finally {
            frame.dispose();
          }
        })) {
          return;
        }
        frame.dispose();
      },
      [params, faces, detector, runner],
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
            // ML Kit reads YUV frames; other looks keep the faster GPU format.
            pixelFormat={look?.slim || look?.mask ? "yuv" : undefined}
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

type DetectedFace = ReturnType<ReturnType<typeof useFaceDetector>["detectFaces"]>[number];

/**
 * Smooths detections into the tracked list, as the server's face.Tracker
 * does: a new detection moves the nearest track halfway, at most two faces
 * are kept and a face missed six rounds in a row is dropped.
 */
function trackFaces(store: { getDirty(): number[]; setBlocking(v: number[]): void }, found: DetectedFace[]) {
  "worklet";
  const prev = store.getDirty();
  const tracks: number[][] = [];
  for (let i = 2; i + 6 <= prev.length; i += 6) tracks.push(prev.slice(i, i + 6));
  const used = tracks.map(() => false);
  let fw = prev[0] ?? 0;
  let fh = prev[1] ?? 0;
  for (const f of found) {
    fw = f.frameWidth;
    fh = f.frameHeight;
    const b = f.bounds;
    const cx = b.x + b.width / 2;
    const cy = b.y + b.height / 2;
    let dx = 0;
    let dy = 1;
    const l = f.landmarks;
    if (l?.LEFT_EYE && l.RIGHT_EYE && l.MOUTH_BOTTOM) {
      const vx = l.MOUTH_BOTTOM.x - (l.LEFT_EYE.x + l.RIGHT_EYE.x) / 2;
      const vy = l.MOUTH_BOTTOM.y - (l.LEFT_EYE.y + l.RIGHT_EYE.y) / 2;
      const n = Math.hypot(vx, vy);
      if (n > 0) {
        dx = vx / n;
        dy = vy / n;
      }
    }
    let best = -1;
    let bestDist = Infinity;
    tracks.forEach((t, i) => {
      const dist = Math.hypot(cx - t[0]!, cy - t[1]!);
      if (!used[i] && dist < t[2]! && dist < bestDist) {
        best = i;
        bestDist = dist;
      }
    });
    if (best < 0) {
      if (tracks.length < 2) {
        tracks.push([cx, cy, b.width, dx, dy, 0]);
        used.push(true);
      }
      continue;
    }
    const t = tracks[best]!;
    const ndx = (t[3]! + dx) / 2;
    const ndy = (t[4]! + dy) / 2;
    const n = Math.hypot(ndx, ndy) || 1;
    tracks[best] = [(t[0]! + cx) / 2, (t[1]! + cy) / 2, (t[2]! + b.width) / 2, ndx / n, ndy / n, 0];
    used[best] = true;
  }
  const out = [fw, fh];
  tracks.forEach((t, i) => {
    const missed = used[i] ? 0 : t[5]! + 1;
    if (missed <= 6) out.push(t[0]!, t[1]!, t[2]!, t[3]!, t[4]!, missed);
  });
  store.setBlocking(out);
}

const styles = StyleSheet.create({
  stage: { flex: 1, backgroundColor: color.surface, overflow: "hidden" },
  placeholder: { flex: 1, alignItems: "center", justifyContent: "center", gap: 18, padding: 24 },
  label: { fontFamily: "monospace", fontSize: 10, letterSpacing: 2, color: color.muted },
});
