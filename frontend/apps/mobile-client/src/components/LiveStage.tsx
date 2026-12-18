import { forwardRef, type ReactNode } from "react";
import type { StyleProp, ViewStyle } from "react-native";
import type { Look } from "../lib/look";

// Go LIVE from the phone (ADR 0020 phase 2). The Android and iPhone apps
// have the native encoder (modules/loop-live, LiveStage.android.tsx and
// LiveStage.ios.tsx); the web build keeps the external-encoder flow, so
// this stand-in is never shown.

/** previewing, connecting, live, failed, ended, camera-error or look-error (see LivePipeline). */
// reconnecting (detail: seconds left) and bitrate (detail: kbit/s) come from
// the reconnect and adaptive bitrate of ADR 0048.
export type LiveState = "starting" | "previewing" | "camera" | "connecting" | "live" | "reconnecting" | "bitrate" | "failed" | "ended" | "camera-error" | "look-error";

export interface LiveHandle {
  /** Starts streaming what the stage shows to the RTMP(S) ingest. */
  publish(url: string, key: string): Promise<void>;
  /** Ends the stream (the server ends the LIVE when the encoder leaves). */
  stop(): Promise<void>;
}

export interface LiveStageProps {
  facing: "front" | "back";
  look?: Look;
  muted?: boolean;
  label: string;
  style?: StyleProp<ViewStyle>;
  children?: ReactNode;
  onStatus?: (state: LiveState, detail: string) => void;
}

/** True when this app can stream from its own camera. */
export const liveFromPhone = false;

export const LiveStage = forwardRef<LiveHandle, LiveStageProps>(function LiveStage() {
  return null;
});
