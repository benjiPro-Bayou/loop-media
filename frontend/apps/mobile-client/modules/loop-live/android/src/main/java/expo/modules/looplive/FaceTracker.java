package expo.modules.looplive;

import java.util.ArrayList;
import java.util.List;

/**
 * Smooths face detections the way the camera preview (CameraStage
 * trackFaces) and the media worker (face.Tracker) do: a detection moves
 * the nearest track halfway, at most two faces are kept and a face missed
 * six rounds in a row is dropped. A face is {cx, cy, width, downX, downY}
 * in pixels of the upright picture.
 */
final class FaceTracker {
  private final List<float[]> tracks = new ArrayList<>(); // cx, cy, w, dx, dy, missed

  synchronized void update(List<float[]> found) {
    boolean[] used = new boolean[tracks.size() + found.size()];
    for (float[] f : found) {
      int best = -1;
      double bestDist = Double.MAX_VALUE;
      for (int i = 0; i < tracks.size(); i++) {
        float[] t = tracks.get(i);
        double d = Math.hypot(f[0] - t[0], f[1] - t[1]);
        if (!used[i] && d < t[2] && d < bestDist) {
          best = i;
          bestDist = d;
        }
      }
      if (best < 0) {
        if (tracks.size() < 2) {
          tracks.add(new float[] {f[0], f[1], f[2], f[3], f[4], 0});
          used[tracks.size() - 1] = true;
        }
        continue;
      }
      float[] t = tracks.get(best);
      float ndx = (t[3] + f[3]) / 2;
      float ndy = (t[4] + f[4]) / 2;
      float n = (float) Math.hypot(ndx, ndy);
      if (n == 0) n = 1;
      tracks.set(best, new float[] {(t[0] + f[0]) / 2, (t[1] + f[1]) / 2, (t[2] + f[2]) / 2, ndx / n, ndy / n, 0});
      used[best] = true;
    }
    List<float[]> kept = new ArrayList<>();
    for (int i = 0; i < tracks.size(); i++) {
      float[] t = tracks.get(i);
      float missed = used[i] ? 0 : t[5] + 1;
      if (missed <= 6) kept.add(new float[] {t[0], t[1], t[2], t[3], t[4], missed});
    }
    tracks.clear();
    tracks.addAll(kept);
  }

  synchronized void clear() {
    tracks.clear();
  }

  /** Up to two faces, scaled by s, as {cx, cy, width, downX, downY}. */
  synchronized List<float[]> faces(float s) {
    List<float[]> out = new ArrayList<>();
    for (float[] t : tracks) out.add(new float[] {t[0] * s, t[1] * s, t[2] * s, t[3], t[4]});
    return out;
  }
}
