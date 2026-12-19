import type { VideoSource } from "expo-video";

/**
 * The player source for a playback URL: HLS for the server's .m3u8
 * streams, the player's own detection for anything else (the demo build's
 * bundled MP4 clips and videos posted from the phone).
 */
export function streamSource(url: string): VideoSource {
  const local = !/^https?:/i.test(url) || /\.mp4(\?|$)/i.test(url);
  return { uri: url, contentType: local ? "auto" : "hls" };
}
