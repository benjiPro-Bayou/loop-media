package expo.modules.looplive;

import android.graphics.Bitmap;
import android.graphics.PointF;
import com.google.mlkit.vision.common.InputImage;
import com.google.mlkit.vision.face.Face;
import com.google.mlkit.vision.face.FaceDetection;
import com.google.mlkit.vision.face.FaceDetector;
import com.google.mlkit.vision.face.FaceDetectorOptions;
import com.google.mlkit.vision.face.FaceLandmark;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.atomic.AtomicBoolean;

/**
 * Finds faces for face slimming with ML Kit, the same detector and options
 * the camera preview uses (react-native-vision-camera-face-detector). One
 * detection runs at a time; frames that arrive meanwhile are skipped.
 */
final class FaceFinder {
  private final FaceDetector detector = FaceDetection.getClient(new FaceDetectorOptions.Builder()
      .setPerformanceMode(FaceDetectorOptions.PERFORMANCE_MODE_FAST)
      .setLandmarkMode(FaceDetectorOptions.LANDMARK_MODE_ALL)
      .setMinFaceSize(0.15f)
      .build());
  private final AtomicBoolean busy = new AtomicBoolean();

  boolean idle() {
    return !busy.get();
  }

  /** Detects faces in an upright bitmap and feeds them to the tracker. */
  void detect(Bitmap b, FaceTracker tracker) {
    if (!busy.compareAndSet(false, true)) return;
    try {
      detector.process(InputImage.fromBitmap(b, 0))
          .addOnSuccessListener(Runnable::run, faces -> tracker.update(convert(faces)))
          .addOnCompleteListener(Runnable::run, t -> busy.set(false));
    } catch (RuntimeException e) {
      busy.set(false);
    }
  }

  void close() {
    detector.close();
  }

  private static List<float[]> convert(List<Face> faces) {
    List<float[]> out = new ArrayList<>();
    for (Face f : faces) {
      float cx = f.getBoundingBox().exactCenterX();
      float cy = f.getBoundingBox().exactCenterY();
      float dx = 0;
      float dy = 1;
      FaceLandmark le = f.getLandmark(FaceLandmark.LEFT_EYE);
      FaceLandmark re = f.getLandmark(FaceLandmark.RIGHT_EYE);
      FaceLandmark mb = f.getLandmark(FaceLandmark.MOUTH_BOTTOM);
      if (le != null && re != null && mb != null) {
        PointF l = le.getPosition();
        PointF r = re.getPosition();
        PointF m = mb.getPosition();
        float vx = m.x - (l.x + r.x) / 2;
        float vy = m.y - (l.y + r.y) / 2;
        float n = (float) Math.hypot(vx, vy);
        if (n > 0) {
          dx = vx / n;
          dy = vy / n;
        }
      }
      out.add(new float[] {cx, cy, f.getBoundingBox().width(), dx, dy});
    }
    return out;
  }
}
