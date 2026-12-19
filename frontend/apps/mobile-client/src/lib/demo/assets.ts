import { Asset } from "expo-asset";

// The demo build's sample clips and covers, bundled in the APK (made by
// scripts/demo-clips.sh). expo-asset copies them to the app's cache so the
// video player and <Image> can open them by URI.
const clips = [
  require("../../../assets/demo/clip0.mp4"),
  require("../../../assets/demo/clip1.mp4"),
  require("../../../assets/demo/clip2.mp4"),
  require("../../../assets/demo/clip3.mp4"),
  require("../../../assets/demo/clip4.mp4"),
  require("../../../assets/demo/clip5.mp4"),
  require("../../../assets/demo/clip6.mp4"),
  require("../../../assets/demo/clip7.mp4"),
] as number[];
const thumbs = [
  require("../../../assets/demo/thumb0.jpg"),
  require("../../../assets/demo/thumb1.jpg"),
  require("../../../assets/demo/thumb2.jpg"),
  require("../../../assets/demo/thumb3.jpg"),
  require("../../../assets/demo/thumb4.jpg"),
  require("../../../assets/demo/thumb5.jpg"),
  require("../../../assets/demo/thumb6.jpg"),
  require("../../../assets/demo/thumb7.jpg"),
] as number[];

export interface DemoMedia {
  clips: string[];
  thumbs: string[];
}

let loading: Promise<DemoMedia> | null = null;

/** Resolves the bundled clips and covers to URIs (once). */
export function loadDemoMedia(): Promise<DemoMedia> {
  loading ??= (async () => {
    const uri = async (m: number) => {
      const a = Asset.fromModule(m);
      try {
        await a.downloadAsync();
      } catch {
        // Fall back to the asset's own URI.
      }
      return a.localUri ?? a.uri;
    };
    return { clips: await Promise.all(clips.map(uri)), thumbs: await Promise.all(thumbs.map(uri)) };
  })();
  return loading;
}
