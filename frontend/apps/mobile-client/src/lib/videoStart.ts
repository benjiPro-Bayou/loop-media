// Video start times (ADR 0055): how long from a video coming on screen to
// its first frame playing. The player records it; the next view report
// for that video carries it as start_ms for the video-start SLO.
const starts = new Map<string, number>();

export function recordVideoStart(videoId: string, ms: number): void {
  if (ms >= 0 && ms <= 60_000) starts.set(videoId, Math.round(ms));
  if (starts.size > 50) starts.delete(starts.keys().next().value as string);
}

export function takeVideoStart(videoId: string): number | undefined {
  const ms = starts.get(videoId);
  starts.delete(videoId);
  return ms;
}
