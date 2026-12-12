import { CameraView, useCameraPermissions, type CameraType } from "expo-camera";
import { forwardRef, useImperativeHandle, type ReactNode } from "react";
import { StyleSheet, Text, View, type StyleProp, type ViewStyle } from "react-native";
import type { Look } from "../lib/look";
import { color } from "../lib/theme";
import type { CameraHandle } from "./CameraStage";
import { Button } from "./ui";

// Web build of the camera stage (used by the browser preview and its
// tests). The browser shows the plain camera; looks preview and record in
// the phone app, and the server still bakes the chosen look into uploads.
export const CameraStage = forwardRef<CameraHandle, { facing: CameraType; torch?: boolean; mute?: boolean; look?: Look; label: string; style?: StyleProp<ViewStyle>; children?: ReactNode; onReady?: () => void }>(
  function CameraStage({ facing, label, style, children, onReady }, ref) {
    const [cam, askCam] = useCameraPermissions();
    useImperativeHandle(ref, () => ({
      record: () => Promise.reject(new Error("Recording works in the phone app. Use Upload here.")),
      stop: () => undefined,
    }));
    return (
      <View style={[styles.stage, style]}>
        {cam?.granted ? (
          <CameraView style={StyleSheet.absoluteFill} facing={facing} mode="video" onCameraReady={onReady} />
        ) : (
          <View style={styles.placeholder}>
            <Text style={styles.label}>{label}</Text>
            {cam && !cam.granted ? (
              <Button
                label={cam.canAskAgain === false ? "Camera access is off in Settings" : "Allow camera and microphone"}
                variant="secondary"
                icon="photo-camera"
                disabled={cam.canAskAgain === false}
                onPress={() => void askCam()}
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
