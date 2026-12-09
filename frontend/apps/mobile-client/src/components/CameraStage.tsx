import { CameraView, useCameraPermissions, useMicrophonePermissions, type CameraType } from "expo-camera";
import { forwardRef, type ReactNode } from "react";
import { Platform, StyleSheet, Text, View, type StyleProp, type ViewStyle } from "react-native";
import { color } from "../lib/theme";
import { Button } from "./ui";

// Camera preview shared by Create, Duet and Go LIVE. Asks for camera and
// microphone access first; without access (or on a computer without a
// camera) it shows the design's placeholder with the request button.
export const CameraStage = forwardRef<CameraView, { facing: CameraType; torch?: boolean; mute?: boolean; label: string; style?: StyleProp<ViewStyle>; children?: ReactNode; onReady?: () => void }>(
  function CameraStage({ facing, torch, mute, label, style, children, onReady }, ref) {
    const [cam, askCam] = useCameraPermissions();
    const [mic, askMic] = useMicrophonePermissions();
    const allowed = !!cam?.granted && (Platform.OS === "web" || !!mic?.granted);
    return (
      <View style={[styles.stage, style]}>
        {allowed ? (
          <CameraView ref={ref} style={StyleSheet.absoluteFill} facing={facing} mode="video" mute={mute} enableTorch={torch} onCameraReady={onReady} />
        ) : (
          <View style={styles.placeholder}>
            <Text style={styles.label}>{label}</Text>
            {cam && (!cam.granted || (Platform.OS !== "web" && mic && !mic.granted)) ? (
              <Button
                label={cam.canAskAgain === false ? "Camera access is off in Settings" : "Allow camera and microphone"}
                variant="secondary"
                icon="photo-camera"
                disabled={cam.canAskAgain === false}
                onPress={() => void askCam().then(() => (Platform.OS === "web" ? undefined : askMic()))}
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
