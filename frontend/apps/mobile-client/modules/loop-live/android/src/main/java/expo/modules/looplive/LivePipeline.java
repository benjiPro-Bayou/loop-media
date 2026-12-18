package expo.modules.looplive;

import android.annotation.SuppressLint;
import android.content.Context;
import android.graphics.Bitmap;
import android.graphics.SurfaceTexture;
import android.hardware.camera2.CameraAccessException;
import android.hardware.camera2.CameraCaptureSession;
import android.hardware.camera2.CameraCharacteristics;
import android.hardware.camera2.CameraDevice;
import android.hardware.camera2.CameraManager;
import android.hardware.camera2.CaptureRequest;
import android.hardware.camera2.params.StreamConfigurationMap;
import android.media.AudioFormat;
import android.media.AudioRecord;
import android.media.MediaCodec;
import android.media.MediaCodecInfo;
import android.media.MediaFormat;
import android.media.MediaRecorder;
import android.opengl.EGL14;
import android.opengl.EGLSurface;
import android.opengl.GLES11Ext;
import android.opengl.GLES20;
import android.os.Bundle;
import android.os.SystemClock;
import android.os.Handler;
import android.os.HandlerThread;
import android.util.Log;
import android.util.Range;
import android.util.Size;
import android.view.Surface;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.FloatBuffer;
import java.util.Collections;
import java.util.List;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import javax.net.ssl.HttpsURLConnection;

/**
 * Go LIVE from the phone (ADR 0020 phase 2, ADR 0039): the camera picture
 * goes through the same look shader the preview uses, on the GPU, and the
 * result is both shown on screen and encoded (H.264 + AAC) and published
 * over RTMPS, so viewers see exactly what the creator sees.
 *
 * <p>Passes, all on one GL thread: camera (external texture) to an upright,
 * unmirrored 720x1280 picture; the look shader (when a look is on); then a
 * copy to the encoder and a mirrored (front camera) copy to the screen.
 * Face slimming reads a small copy back every third frame for ML Kit.
 * Camera callbacks run on the GL thread too, so all state lives there.
 */
public final class LivePipeline implements SurfaceTexture.OnFrameAvailableListener {
  public interface Events {
    /** previewing, connecting, live, failed (detail = reason), ended, camera-error. */
    void onState(String state, String detail);
  }

  public static final int OUT_W = 720;
  public static final int OUT_H = 1280;
  static final int FPS = 30;
  static final int VIDEO_BPS = 2_500_000;
  static final int AUDIO_BPS = 128_000;
  static final int SAMPLE_RATE = 44100;
  private static final int FACE_W = 270;
  private static final int FACE_H = 480;
  private static final String TAG = "LoopLive";

  private static final String VERTEX =
      "attribute vec4 aPos;\nattribute vec4 aTex;\nuniform mat4 uSt;\nvarying vec2 vTex;\n"
          + "void main() { gl_Position = aPos; vTex = (uSt * aTex).xy; }\n";
  private static final String COPY_OES =
      "#extension GL_OES_EGL_image_external : require\nprecision mediump float;\n"
          + "uniform samplerExternalOES uTex;\nvarying vec2 vTex;\n"
          + "void main() { gl_FragColor = texture2D(uTex, vTex); }\n";
  private static final String COPY_2D =
      "precision mediump float;\nuniform sampler2D uTex;\nvarying vec2 vTex;\n"
          + "void main() { gl_FragColor = texture2D(uTex, vTex); }\n";
  private static final float[] IDENTITY = {1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1};

  /** A look from JS: GLSL plus uniform values (lookGlsl and lookUniforms). */
  public static final class Look {
    final String glsl;
    final String[] names;
    final int[] sizes;
    final float[] values;
    final boolean slim;

    public Look(String glsl, String[] names, int[] sizes, float[] values, boolean slim) {
      this.glsl = glsl;
      this.names = names;
      this.sizes = sizes;
      this.values = values;
      this.slim = slim;
    }
  }

  private final Context context;
  private final Events events;
  private final HandlerThread thread;
  private final Handler gl;
  private final long startNs = System.nanoTime();

  // GL thread state.
  private Gl egl;
  private int oesTex;
  private SurfaceTexture camTexture;
  private Surface camSurface;
  private Gl.Target upright;
  private Gl.Target looked;
  private Gl.Target small;
  private Gl.Target lastOut;
  private int copyOes;
  private int copy2d;
  private int lookProg;
  private int[] lookLocs = new int[0];
  private int timeLoc = -1;
  private final int[] slimLocs = new int[4];
  private Look look;
  private String lookGlsl;
  private final float[] st = new float[16];
  private FloatBuffer copyQuad;
  private final FloatBuffer fullQuad = Gl.quad(new float[] {0, 0, 1, 0, 0, 1, 1, 1});
  private final FloatBuffer faceQuad = Gl.quad(new float[] {0, 1, 1, 1, 0, 0, 1, 0});
  private FloatBuffer previewQuad;
  private Surface previewSurface;
  private EGLSurface previewEgl = EGL14.EGL_NO_SURFACE;
  private int previewW;
  private int previewH;
  private boolean released;
  private long lastFrameNs;
  private int frameNo;
  private ByteBuffer facePixels;
  private Bitmap faceBitmap;
  private final FaceTracker tracker = new FaceTracker();
  private FaceFinder finder;

  // Camera (GL thread).
  private boolean front = true;
  private boolean paused;
  private CameraDevice device;
  private CameraCaptureSession session;
  private int sensorOrientation;
  private Size camSize;
  private Range<Integer> fpsRange;
  private int openAttempts;
  private int cameraGen;

  // Publishing.
  private RtmpPublisher pub;
  private MediaCodec venc;
  private HandlerThread encThread;
  private EGLSurface encoderEgl = EGL14.EGL_NO_SURFACE;
  private Surface encoderSurface;
  private AudioLoop audio;
  private volatile boolean muted;
  // Reconnect and adaptive bitrate (ADR 0048).
  static final long RECONNECT_WINDOW_MS = 25_000; // the server waits 30 s
  private String pubUrl;
  private String pubKey;
  private boolean wasLive;
  private long droppedAtMs;
  private int attempts;
  private Bitrate abr = new Bitrate(VIDEO_BPS);

  public LivePipeline(Context context, Events events) {
    this.context = context.getApplicationContext();
    this.events = events;
    thread = new HandlerThread("loop-live-gl");
    thread.start();
    gl = new Handler(thread.getLooper());
    gl.post(this::initGl);
  }

  // ---- Public API (any thread) ----

  /** Shows the picture on this surface (null detaches; waits until done). */
  public void setPreview(Surface s, int w, int h) {
    CountDownLatch done = new CountDownLatch(1);
    gl.post(() -> {
      try {
        attachPreview(s, w, h);
      } finally {
        done.countDown();
      }
    });
    try {
      done.await(2, TimeUnit.SECONDS);
    } catch (InterruptedException e) {
      Thread.currentThread().interrupt();
    }
  }

  public void setFacing(boolean useFront) {
    gl.post(() -> {
      if (front == useFront) return;
      front = useFront;
      tracker.clear();
      updatePreviewQuad();
      closeCamera();
      openCamera();
    });
  }

  public void setLook(Look l) {
    gl.post(() -> applyLook(l));
  }

  public void setMuted(boolean m) {
    muted = m;
  }

  /** The app went to the background (camera is taken away) or came back. */
  public void setPaused(boolean p) {
    gl.post(() -> {
      if (paused == p) return;
      paused = p;
      if (p) closeCamera();
      else openCamera();
    });
  }

  public void publish(String url, String key) {
    gl.post(() -> {
      if (pub != null) return;
      gl.removeCallbacks(retry);
      pubUrl = url;
      pubKey = key;
      wasLive = false;
      attempts = 0;
      abr = new Bitrate(VIDEO_BPS);
      startPublishing(url, key);
    });
  }

  public void stopPublishing() {
    gl.post(() -> {
      boolean retrying = pubUrl != null && pub == null;
      pubUrl = null;
      pubKey = null;
      gl.removeCallbacks(retry);
      if (pub == null && !retrying) return;
      endPublishing();
      events.onState("ended", null);
    });
  }

  public void release() {
    gl.post(() -> {
      if (released) return;
      released = true;
      pubUrl = null;
      gl.removeCallbacks(retry);
      endPublishing();
      closeCamera();
      if (finder != null) finder.close();
      attachPreview(null, 0, 0);
      if (camTexture != null) camTexture.release();
      if (camSurface != null) camSurface.release();
      if (egl != null) egl.release();
      thread.quitSafely();
    });
  }

  // ---- GL thread ----

  private void initGl() {
    try {
      egl = new Gl();
      egl.init();
      copyOes = Gl.program(VERTEX, COPY_OES);
      copy2d = Gl.program(VERTEX, COPY_2D);
      oesTex = Gl.oesTexture();
      camTexture = new SurfaceTexture(oesTex);
      camTexture.setOnFrameAvailableListener(this, gl);
      camSurface = new Surface(camTexture);
      upright = new Gl.Target(OUT_W, OUT_H);
      looked = new Gl.Target(OUT_W, OUT_H);
      small = new Gl.Target(FACE_W, FACE_H);
      lastOut = upright;
      GLES20.glBindFramebuffer(GLES20.GL_FRAMEBUFFER, 0);
    } catch (RuntimeException e) {
      Log.e(TAG, "GL setup failed", e);
      events.onState("failed", "This phone's graphics can't run the LIVE camera: " + e.getMessage());
    }
  }

  private void attachPreview(Surface s, int w, int h) {
    if (egl == null) return;
    if (s == previewSurface && s != null) {
      previewW = w;
      previewH = h;
      updatePreviewQuad();
      return;
    }
    if (previewEgl != EGL14.EGL_NO_SURFACE) {
      egl.makeOffscreen();
      egl.destroy(previewEgl);
      previewEgl = EGL14.EGL_NO_SURFACE;
    }
    previewSurface = s;
    previewW = w;
    previewH = h;
    if (s != null) {
      try {
        previewEgl = egl.windowSurface(s);
      } catch (RuntimeException e) {
        Log.w(TAG, "preview surface", e);
      }
      updatePreviewQuad();
      openCamera();
    } else if (pub == null) {
      closeCamera();
    }
  }

  private void updatePreviewQuad() {
    if (previewW <= 0 || previewH <= 0) return;
    // Cover the view with the 9:16 picture; mirror the front camera.
    float out = (float) OUT_W / OUT_H;
    float view = (float) previewW / previewH;
    float fu = view > out ? 1 : view / out;
    float fv = view > out ? out / view : 1;
    float[] c = new float[8];
    float[][] corners = {{0, 0}, {1, 0}, {0, 1}, {1, 1}};
    for (int i = 0; i < 4; i++) {
      float u = 0.5f + (corners[i][0] - 0.5f) * fu;
      c[i * 2] = front ? 1 - u : u;
      c[i * 2 + 1] = 0.5f + (corners[i][1] - 0.5f) * fv;
    }
    previewQuad = Gl.quad(c);
  }

  private void applyLook(Look l) {
    if (egl == null) return;
    look = l;
    if (l == null || l.glsl == null || l.glsl.isEmpty()) {
      if (lookProg != 0) GLES20.glDeleteProgram(lookProg);
      lookProg = 0;
      lookGlsl = null;
      return;
    }
    if (!l.glsl.equals(lookGlsl)) {
      if (lookProg != 0) GLES20.glDeleteProgram(lookProg);
      lookProg = 0;
      try {
        lookProg = Gl.program(VERTEX, l.glsl);
        lookGlsl = l.glsl;
      } catch (RuntimeException e) {
        Log.e(TAG, "look shader", e);
        lookGlsl = null;
        events.onState("look-error", e.getMessage());
        return;
      }
    }
    lookLocs = new int[l.names.length];
    timeLoc = -1;
    for (int i = 0; i < l.names.length; i++) {
      lookLocs[i] = GLES20.glGetUniformLocation(lookProg, l.names[i]);
      if ("time".equals(l.names[i])) timeLoc = i;
    }
    String[] faceNames = {"face0", "down0", "face1", "down1"};
    for (int i = 0; i < 4; i++) slimLocs[i] = GLES20.glGetUniformLocation(lookProg, faceNames[i]);
    if (!l.slim) tracker.clear();
  }

  @Override
  public void onFrameAvailable(SurfaceTexture t) {
    if (released || egl == null) return;
    try {
      egl.makeOffscreen();
      camTexture.updateTexImage();
      camTexture.getTransformMatrix(st);
      if (copyQuad == null) return;
      lastFrameNs = System.nanoTime();
      renderFrame();
      present(lastFrameNs);
    } catch (RuntimeException e) {
      Log.w(TAG, "frame", e);
    }
  }

  private void renderFrame() {
    upright.bind();
    GLES20.glUseProgram(copyOes);
    GLES20.glUniformMatrix4fv(GLES20.glGetUniformLocation(copyOes, "uSt"), 1, false, st, 0);
    GLES20.glActiveTexture(GLES20.GL_TEXTURE0);
    GLES20.glBindTexture(GLES11Ext.GL_TEXTURE_EXTERNAL_OES, oesTex);
    GLES20.glUniform1i(GLES20.glGetUniformLocation(copyOes, "uTex"), 0);
    Gl.drawQuad(copyQuad);
    lastOut = upright;
    boolean slim = look != null && look.slim && lookProg != 0;
    if (slim && frameNo++ % 3 == 0) findFaces();
    if (lookProg != 0) {
      looked.bind();
      GLES20.glUseProgram(lookProg);
      GLES20.glActiveTexture(GLES20.GL_TEXTURE0);
      GLES20.glBindTexture(GLES20.GL_TEXTURE_2D, upright.tex);
      GLES20.glUniform1i(GLES20.glGetUniformLocation(lookProg, "src"), 0);
      GLES20.glUniformMatrix4fv(GLES20.glGetUniformLocation(lookProg, "uSt"), 1, false, IDENTITY, 0);
      setLookUniforms(slim);
      Gl.drawQuad(fullQuad);
      lastOut = looked;
    }
    GLES20.glBindFramebuffer(GLES20.GL_FRAMEBUFFER, 0);
  }

  private void setLookUniforms(boolean slim) {
    int o = 0;
    for (int i = 0; i < look.names.length; i++) {
      int n = look.sizes[i];
      int loc = lookLocs[i];
      if (loc >= 0) {
        if (i == timeLoc) {
          GLES20.glUniform1f(loc, ((System.nanoTime() - startNs) / 1e9f) % 1000f);
        } else if (n == 1) {
          GLES20.glUniform1f(loc, look.values[o]);
        } else if (n == 2) {
          GLES20.glUniform2f(loc, look.values[o], look.values[o + 1]);
        } else if (n == 3) {
          GLES20.glUniform3f(loc, look.values[o], look.values[o + 1], look.values[o + 2]);
        } else if (n == 4) {
          GLES20.glUniform4f(loc, look.values[o], look.values[o + 1], look.values[o + 2], look.values[o + 3]);
        }
      }
      o += n;
    }
    // Faces from the tracker, in pixels of the upright 720x1280 picture.
    List<float[]> faces = slim ? tracker.faces((float) OUT_W / FACE_W) : Collections.<float[]>emptyList();
    for (int i = 0; i < 2; i++) {
      float[] f = i < faces.size() ? faces.get(i) : null;
      if (slimLocs[i * 2] >= 0) {
        if (f != null) GLES20.glUniform4f(slimLocs[i * 2], f[0], f[1], f[2], 1);
        else GLES20.glUniform4f(slimLocs[i * 2], 0, 0, 0, 0);
      }
      if (slimLocs[i * 2 + 1] >= 0) {
        if (f != null) GLES20.glUniform2f(slimLocs[i * 2 + 1], f[3], f[4]);
        else GLES20.glUniform2f(slimLocs[i * 2 + 1], 0, 1);
      }
    }
  }

  private void findFaces() {
    if (finder == null) finder = new FaceFinder();
    if (!finder.idle()) return;
    small.bind();
    GLES20.glUseProgram(copy2d);
    GLES20.glUniformMatrix4fv(GLES20.glGetUniformLocation(copy2d, "uSt"), 1, false, IDENTITY, 0);
    GLES20.glActiveTexture(GLES20.GL_TEXTURE0);
    GLES20.glBindTexture(GLES20.GL_TEXTURE_2D, upright.tex);
    GLES20.glUniform1i(GLES20.glGetUniformLocation(copy2d, "uTex"), 0);
    Gl.drawQuad(faceQuad); // drawn upside down so rows read back top first
    if (facePixels == null) {
      facePixels = ByteBuffer.allocateDirect(FACE_W * FACE_H * 4).order(ByteOrder.nativeOrder());
    }
    facePixels.position(0);
    GLES20.glReadPixels(0, 0, FACE_W, FACE_H, GLES20.GL_RGBA, GLES20.GL_UNSIGNED_BYTE, facePixels);
    facePixels.position(0);
    // ML Kit keeps the bitmap until it is done, so each detection gets its own.
    Bitmap b = Bitmap.createBitmap(FACE_W, FACE_H, Bitmap.Config.ARGB_8888);
    b.copyPixelsFromBuffer(facePixels);
    finder.detect(b, tracker);
  }

  private void present(long ptsNs) {
    if (encoderEgl != EGL14.EGL_NO_SURFACE) {
      egl.makeCurrent(encoderEgl);
      blit(lastOut, fullQuad, OUT_W, OUT_H);
      egl.swap(encoderEgl, ptsNs);
    }
    if (previewEgl != EGL14.EGL_NO_SURFACE && previewQuad != null) {
      egl.makeCurrent(previewEgl);
      blit(lastOut, previewQuad, previewW, previewH);
      if (!egl.swap(previewEgl, -1)) Log.w(TAG, "preview swap failed");
    }
    egl.makeOffscreen();
  }

  private void blit(Gl.Target src, FloatBuffer quad, int w, int h) {
    GLES20.glBindFramebuffer(GLES20.GL_FRAMEBUFFER, 0);
    GLES20.glViewport(0, 0, w, h);
    GLES20.glUseProgram(copy2d);
    GLES20.glUniformMatrix4fv(GLES20.glGetUniformLocation(copy2d, "uSt"), 1, false, IDENTITY, 0);
    GLES20.glActiveTexture(GLES20.GL_TEXTURE0);
    GLES20.glBindTexture(GLES20.GL_TEXTURE_2D, src.tex);
    GLES20.glUniform1i(GLES20.glGetUniformLocation(copy2d, "uTex"), 0);
    Gl.drawQuad(quad);
  }

  // While LIVE without camera frames (app in the background, camera
  // switching), the last picture is sent again so the stream stays up.
  private final Runnable heartbeat = new Runnable() {
    @Override
    public void run() {
      if (pub == null || released) return;
      long now = System.nanoTime();
      if (now - lastFrameNs > 250_000_000L) {
        try {
          present(now);
        } catch (RuntimeException e) {
          Log.w(TAG, "heartbeat", e);
        }
      }
      gl.postDelayed(this, 100);
    }
  };

  // ---- Camera (GL thread) ----

  @SuppressLint("MissingPermission")
  private void openCamera() {
    if (released || paused || device != null || egl == null || camTexture == null) return;
    if (previewEgl == EGL14.EGL_NO_SURFACE && pub == null) return;
    CameraManager m = (CameraManager) context.getSystemService(Context.CAMERA_SERVICE);
    try {
      String id = pickCamera(m);
      if (id == null) {
        events.onState("camera-error", "No camera found");
        return;
      }
      CameraCharacteristics c = m.getCameraCharacteristics(id);
      Integer so = c.get(CameraCharacteristics.SENSOR_ORIENTATION);
      sensorOrientation = so == null ? 0 : so;
      StreamConfigurationMap map = c.get(CameraCharacteristics.SCALER_STREAM_CONFIGURATION_MAP);
      camSize = chooseSize(map == null ? null : map.getOutputSizes(SurfaceTexture.class));
      fpsRange = chooseFps(c.get(CameraCharacteristics.CONTROL_AE_AVAILABLE_TARGET_FPS_RANGES));
      camTexture.setDefaultBufferSize(camSize.getWidth(), camSize.getHeight());
      copyQuad = Gl.quad(cameraCoords(camSize, sensorOrientation));
      final int gen = ++cameraGen;
      m.openCamera(id, new CameraDevice.StateCallback() {
        @Override
        public void onOpened(CameraDevice d) {
          if (gen != cameraGen || released || paused) {
            d.close();
            return;
          }
          device = d;
          openAttempts = 0;
          startSession(d, gen);
        }

        @Override
        public void onDisconnected(CameraDevice d) {
          d.close();
          if (device == d) device = null;
        }

        @Override
        public void onError(CameraDevice d, int error) {
          d.close();
          if (device == d) device = null;
          if (gen == cameraGen) retryCamera("Camera error " + error);
        }
      }, gl);
    } catch (CameraAccessException | SecurityException | IllegalArgumentException e) {
      retryCamera(e.getMessage());
    }
  }

  // The camera can still be held by the previous screen for a moment.
  private void retryCamera(String why) {
    if (openAttempts++ < 15) {
      gl.postDelayed(this::openCamera, 300);
    } else {
      events.onState("camera-error", why);
    }
  }

  private String pickCamera(CameraManager m) throws CameraAccessException {
    String fallback = null;
    for (String id : m.getCameraIdList()) {
      Integer f = m.getCameraCharacteristics(id).get(CameraCharacteristics.LENS_FACING);
      if (f == null) continue;
      if (f == (front ? CameraCharacteristics.LENS_FACING_FRONT : CameraCharacteristics.LENS_FACING_BACK)) return id;
      if (fallback == null) fallback = id;
    }
    return fallback;
  }

  @SuppressWarnings("deprecation")
  private void startSession(CameraDevice d, int gen) {
    try {
      d.createCaptureSession(Collections.singletonList(camSurface), new CameraCaptureSession.StateCallback() {
        @Override
        public void onConfigured(CameraCaptureSession s) {
          if (gen != cameraGen || device != d) {
            s.close();
            return;
          }
          session = s;
          try {
            CaptureRequest.Builder b = d.createCaptureRequest(CameraDevice.TEMPLATE_RECORD);
            b.addTarget(camSurface);
            b.set(CaptureRequest.CONTROL_MODE, CaptureRequest.CONTROL_MODE_AUTO);
            b.set(CaptureRequest.CONTROL_AF_MODE, CaptureRequest.CONTROL_AF_MODE_CONTINUOUS_VIDEO);
            if (fpsRange != null) b.set(CaptureRequest.CONTROL_AE_TARGET_FPS_RANGE, fpsRange);
            s.setRepeatingRequest(b.build(), null, gl);
            events.onState(pub == null ? "previewing" : "camera", null);
          } catch (CameraAccessException | IllegalStateException e) {
            retryCamera(e.getMessage());
          }
        }

        @Override
        public void onConfigureFailed(CameraCaptureSession s) {
          retryCamera("Camera session failed");
        }
      }, gl);
    } catch (CameraAccessException | IllegalStateException e) {
      retryCamera(e.getMessage());
    }
  }

  private void closeCamera() {
    cameraGen++;
    if (session != null) {
      try {
        session.close();
      } catch (RuntimeException ignored) {
        // already gone
      }
      session = null;
    }
    if (device != null) {
      device.close();
      device = null;
    }
  }

  /** Prefers 1280x720 (16:9), else the smallest 16:9 size at least 720 high, else the largest under 1920. */
  static Size chooseSize(Size[] sizes) {
    if (sizes == null || sizes.length == 0) return new Size(1280, 720);
    Size best = null;
    for (Size s : sizes) {
      if (s.getWidth() == 1280 && s.getHeight() == 720) return s;
    }
    for (Size s : sizes) {
      boolean wide = Math.abs(s.getWidth() * 9 - s.getHeight() * 16) < s.getHeight();
      if (wide && s.getHeight() >= 720 && s.getWidth() <= 1920 && (best == null || s.getWidth() < best.getWidth())) best = s;
    }
    if (best != null) return best;
    for (Size s : sizes) {
      if (s.getWidth() <= 1920 && (best == null || s.getWidth() * s.getHeight() > best.getWidth() * best.getHeight())) best = s;
    }
    return best != null ? best : sizes[0];
  }

  static Range<Integer> chooseFps(Range<Integer>[] ranges) {
    if (ranges == null) return null;
    Range<Integer> best = null;
    for (Range<Integer> r : ranges) {
      if (r.getUpper() != FPS) continue;
      if (best == null || r.getLower() > best.getLower()) best = r;
    }
    return best;
  }

  /**
   * Texture coordinates of the output corners (bottom-left, bottom-right,
   * top-left, top-right) in the camera image: rotated clockwise by the
   * sensor orientation to stand upright (portrait app), unmirrored, cropped
   * to 9:16 from the centre.
   */
  static float[] cameraCoords(Size cam, int orientation) {
    boolean sideways = orientation == 90 || orientation == 270;
    float upW = sideways ? cam.getHeight() : cam.getWidth();
    float upH = sideways ? cam.getWidth() : cam.getHeight();
    float src = upW / upH;
    float out = (float) OUT_W / OUT_H;
    float fu = src > out ? out / src : 1;
    float fv = src > out ? 1 : src / out;
    float[][] corners = {{0, 0}, {1, 0}, {0, 1}, {1, 1}};
    float[] c = new float[8];
    for (int i = 0; i < 4; i++) {
      float u = 0.5f + (corners[i][0] - 0.5f) * fu;
      float v = 0.5f + (corners[i][1] - 0.5f) * fv;
      float s;
      float t;
      switch (orientation) {
        case 90:
          s = 1 - v;
          t = u;
          break;
        case 180:
          s = 1 - u;
          t = 1 - v;
          break;
        case 270:
          s = v;
          t = 1 - u;
          break;
        default:
          s = u;
          t = v;
      }
      c[i * 2] = s;
      c[i * 2 + 1] = t;
    }
    return c;
  }

  // ---- Publishing (GL thread) ----

  private void startPublishing(String url, String key) {
    if (pub != null || released) return;
    if (egl == null) {
      events.onState("failed", "The LIVE camera isn't ready");
      return;
    }
    events.onState("connecting", null);
    try {
      pub = new RtmpPublisher(url, key, new RtmpPublisher.Listener() {
        @Override
        public void onPublishing() {
          gl.post(() -> {
            wasLive = true;
            attempts = 0;
            droppedAtMs = 0;
          });
          events.onState("live", null);
        }

        @Override
        public void onFailed(String reason) {
          gl.post(() -> {
            if (pub == null) return;
            endPublishing();
            reconnectOrFail(reason);
          });
        }

        @Override
        public void onNeedKeyframe() {
          requestKeyframe();
        }
      }, HttpsURLConnection.getDefaultHostnameVerifier(), 10_000);
    } catch (IllegalArgumentException e) {
      pub = null;
      pubUrl = null;
      events.onState("failed", e.getMessage());
      return;
    }
    pub.setMetadata(OUT_W, OUT_H, FPS, abr.current() / 1000, AUDIO_BPS / 1000, SAMPLE_RATE, false);
    try {
      startVideoEncoder();
    } catch (Exception e) {
      Log.e(TAG, "video encoder", e);
      endPublishing();
      events.onState("failed", "The video encoder didn't start: " + e.getMessage());
      return;
    }
    audio = new AudioLoop(pub);
    audio.start();
    pub.start();
    openCamera();
    gl.postDelayed(heartbeat, 100);
    gl.postDelayed(adapt, 1000);
  }

  /**
   * After a drop the stream stays LIVE on the server for 30 seconds: try
   * again with the same key, sooner at first, for up to 25 seconds. A
   * stream that never got through fails at once.
   */
  private void reconnectOrFail(String reason) {
    long now = SystemClock.elapsedRealtime();
    if (pubUrl == null || !wasLive) {
      events.onState("failed", reason);
      return;
    }
    if (droppedAtMs == 0) droppedAtMs = now;
    long left = RECONNECT_WINDOW_MS - (now - droppedAtMs);
    if (left <= 0) {
      pubUrl = null;
      events.onState("failed", reason);
      return;
    }
    long wait = Math.min(4000L, 1000L << Math.min(attempts, 2));
    attempts++;
    events.onState("reconnecting", String.valueOf(Math.max(1, left / 1000)));
    gl.postDelayed(retry, Math.min(wait, left));
  }

  private final Runnable retry = new Runnable() {
    @Override
    public void run() {
      if (released || pub != null || pubUrl == null) return;
      startPublishing(pubUrl, pubKey);
    }
  };

  /** Once a second: adjust the encoder bitrate to what the network carries. */
  private final Runnable adapt = new Runnable() {
    @Override
    public void run() {
      RtmpPublisher p = pub;
      MediaCodec v = venc;
      if (p == null || v == null || released) return;
      int next = abr.tick(p.framesDropped(), p.queuedBytes());
      if (next > 0) {
        try {
          Bundle b = new Bundle();
          b.putInt(MediaCodec.PARAMETER_KEY_VIDEO_BITRATE, next);
          v.setParameters(b);
          events.onState("bitrate", String.valueOf(next / 1000));
        } catch (IllegalStateException ignored) {
          // stopping
        }
      }
      gl.postDelayed(this, 1000);
    }
  };

  private void startVideoEncoder() throws Exception {
    MediaFormat f = MediaFormat.createVideoFormat(MediaFormat.MIMETYPE_VIDEO_AVC, OUT_W, OUT_H);
    f.setInteger(MediaFormat.KEY_COLOR_FORMAT, MediaCodecInfo.CodecCapabilities.COLOR_FormatSurface);
    f.setInteger(MediaFormat.KEY_BIT_RATE, abr.current());
    f.setInteger(MediaFormat.KEY_FRAME_RATE, FPS);
    f.setInteger(MediaFormat.KEY_I_FRAME_INTERVAL, 2);
    // Variable bitrate, so the adaptive bitrate's changes take effect.
    f.setInteger(MediaFormat.KEY_BITRATE_MODE, MediaCodecInfo.EncoderCapabilities.BITRATE_MODE_VBR);
    // Baseline: no B-frames, so FLV composition times stay 0.
    f.setInteger(MediaFormat.KEY_PROFILE, MediaCodecInfo.CodecProfileLevel.AVCProfileBaseline);
    f.setInteger(MediaFormat.KEY_LEVEL, MediaCodecInfo.CodecProfileLevel.AVCLevel31);
    venc = MediaCodec.createEncoderByType(MediaFormat.MIMETYPE_VIDEO_AVC);
    try {
      venc.configure(f, null, null, MediaCodec.CONFIGURE_FLAG_ENCODE);
    } catch (RuntimeException e) {
      venc.reset(); // this encoder takes no profile settings: use its defaults
      MediaFormat plain = MediaFormat.createVideoFormat(MediaFormat.MIMETYPE_VIDEO_AVC, OUT_W, OUT_H);
      plain.setInteger(MediaFormat.KEY_COLOR_FORMAT, MediaCodecInfo.CodecCapabilities.COLOR_FormatSurface);
      plain.setInteger(MediaFormat.KEY_BIT_RATE, abr.current());
      plain.setInteger(MediaFormat.KEY_FRAME_RATE, FPS);
      plain.setInteger(MediaFormat.KEY_I_FRAME_INTERVAL, 2);
      venc.configure(plain, null, null, MediaCodec.CONFIGURE_FLAG_ENCODE);
    }
    encThread = new HandlerThread("loop-live-venc");
    encThread.start();
    final RtmpPublisher p = pub;
    venc.setCallback(new MediaCodec.Callback() {
      @Override
      public void onInputBufferAvailable(MediaCodec c, int index) {}

      @Override
      public void onOutputBufferAvailable(MediaCodec c, int index, MediaCodec.BufferInfo info) {
        try {
          ByteBuffer b = c.getOutputBuffer(index);
          if (b != null && info.size > 0) {
            byte[] data = new byte[info.size];
            b.position(info.offset);
            b.get(data, 0, info.size);
            List<byte[]> nals = Flv.splitAnnexB(data, 0, data.length);
            if ((info.flags & MediaCodec.BUFFER_FLAG_CODEC_CONFIG) != 0) {
              sendConfig(p, nals);
            } else {
              boolean key = (info.flags & MediaCodec.BUFFER_FLAG_KEY_FRAME) != 0 || Flv.hasIdr(nals);
              if (key) sendConfig(p, nals); // some encoders repeat SPS/PPS on keyframes only
              byte[] body = Flv.avcFrame(nals, key);
              if (body != null) p.sendVideo(body, info.presentationTimeUs / 1000, key);
            }
          }
          c.releaseOutputBuffer(index, false);
        } catch (IllegalStateException e) {
          // codec stopped meanwhile
        }
      }

      @Override
      public void onError(MediaCodec c, MediaCodec.CodecException e) {
        Log.e(TAG, "video encoder", e);
        p.close();
      }

      @Override
      public void onOutputFormatChanged(MediaCodec c, MediaFormat format) {
        ByteBuffer sps = format.getByteBuffer("csd-0");
        ByteBuffer pps = format.getByteBuffer("csd-1");
        if (sps == null || pps == null) return;
        byte[] a = new byte[sps.remaining()];
        sps.get(a);
        byte[] b = new byte[pps.remaining()];
        pps.get(b);
        List<byte[]> nals = Flv.splitAnnexB(a, 0, a.length);
        nals.addAll(Flv.splitAnnexB(b, 0, b.length));
        sendConfig(p, nals);
      }
    }, new Handler(encThread.getLooper()));
    encoderSurface = venc.createInputSurface();
    encoderEgl = egl.windowSurface(encoderSurface);
    venc.start();
  }

  private static void sendConfig(RtmpPublisher p, List<byte[]> nals) {
    byte[] sps = null;
    byte[] pps = null;
    for (byte[] n : nals) {
      if (Flv.nalType(n) == Flv.NAL_SPS && sps == null) sps = n;
      if (Flv.nalType(n) == Flv.NAL_PPS && pps == null) pps = n;
    }
    if (sps != null && pps != null) p.sendVideoConfig(Flv.avcSequenceHeader(sps, pps));
  }

  private void requestKeyframe() {
    MediaCodec v = venc;
    if (v == null) return;
    try {
      Bundle b = new Bundle();
      b.putInt(MediaCodec.PARAMETER_KEY_REQUEST_SYNC_FRAME, 0);
      v.setParameters(b);
    } catch (IllegalStateException ignored) {
      // stopping
    }
  }

  private void endPublishing() {
    gl.removeCallbacks(heartbeat);
    gl.removeCallbacks(adapt);
    RtmpPublisher p = pub;
    pub = null;
    if (audio != null) {
      audio.stopAndJoin();
      audio = null;
    }
    if (encoderEgl != EGL14.EGL_NO_SURFACE) {
      egl.makeOffscreen();
      egl.destroy(encoderEgl);
      encoderEgl = EGL14.EGL_NO_SURFACE;
    }
    if (venc != null) {
      try {
        venc.stop();
      } catch (IllegalStateException ignored) {
        // already stopped
      }
      venc.release();
      venc = null;
    }
    if (encoderSurface != null) {
      encoderSurface.release();
      encoderSurface = null;
    }
    if (encThread != null) {
      encThread.quitSafely();
      encThread = null;
    }
    if (p != null) new Thread(p::close, "loop-rtmp-close").start();
    if (previewEgl == EGL14.EGL_NO_SURFACE) closeCamera();
  }

  /** Microphone to AAC, on its own thread; silence when muted or without the microphone. */
  private final class AudioLoop extends Thread {
    private final RtmpPublisher p;
    private volatile boolean running = true;

    AudioLoop(RtmpPublisher p) {
      super("loop-live-audio");
      this.p = p;
    }

    void stopAndJoin() {
      running = false;
      try {
        join(1000);
      } catch (InterruptedException e) {
        Thread.currentThread().interrupt();
      }
    }

    @SuppressLint("MissingPermission")
    @Override
    public void run() {
      MediaCodec enc = null;
      AudioRecord rec = null;
      try {
        MediaFormat f = MediaFormat.createAudioFormat(MediaFormat.MIMETYPE_AUDIO_AAC, SAMPLE_RATE, 1);
        f.setInteger(MediaFormat.KEY_AAC_PROFILE, MediaCodecInfo.CodecProfileLevel.AACObjectLC);
        f.setInteger(MediaFormat.KEY_BIT_RATE, AUDIO_BPS);
        f.setInteger(MediaFormat.KEY_MAX_INPUT_SIZE, 8192);
        enc = MediaCodec.createEncoderByType(MediaFormat.MIMETYPE_AUDIO_AAC);
        enc.configure(f, null, null, MediaCodec.CONFIGURE_FLAG_ENCODE);
        enc.start();
        int min = AudioRecord.getMinBufferSize(SAMPLE_RATE, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT);
        try {
          rec = new AudioRecord(MediaRecorder.AudioSource.CAMCORDER, SAMPLE_RATE, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT, Math.max(min, 8192) * 2);
          if (rec.getState() != AudioRecord.STATE_INITIALIZED) {
            rec.release();
            rec = null;
          } else {
            rec.startRecording();
          }
        } catch (RuntimeException e) {
          rec = null; // no microphone permission: send silence
        }
        byte[] pcm = new byte[2048]; // 1024 samples
        long samples = 0;
        long t0 = System.nanoTime();
        MediaCodec.BufferInfo info = new MediaCodec.BufferInfo();
        while (running) {
          int got;
          if (rec != null) {
            got = rec.read(pcm, 0, pcm.length);
            if (got <= 0) got = 0;
          } else {
            long due = t0 + samples * 1_000_000_000L / SAMPLE_RATE;
            long wait = (due - System.nanoTime()) / 1_000_000;
            if (wait > 0) Thread.sleep(wait);
            got = pcm.length;
            java.util.Arrays.fill(pcm, (byte) 0);
          }
          if (got > 0) {
            if (muted) java.util.Arrays.fill(pcm, 0, got, (byte) 0);
            int in = enc.dequeueInputBuffer(10_000);
            if (in >= 0) {
              ByteBuffer b = enc.getInputBuffer(in);
              b.clear();
              int n = Math.min(got, b.remaining());
              b.put(pcm, 0, n);
              long pts = (t0 + samples * 1_000_000_000L / SAMPLE_RATE) / 1000;
              enc.queueInputBuffer(in, 0, n, pts, 0);
              samples += n / 2;
            }
          }
          while (true) {
            int out = enc.dequeueOutputBuffer(info, 0);
            if (out == MediaCodec.INFO_OUTPUT_FORMAT_CHANGED) {
              ByteBuffer csd = enc.getOutputFormat().getByteBuffer("csd-0");
              if (csd != null) {
                byte[] asc = new byte[csd.remaining()];
                csd.get(asc);
                p.sendAudioConfig(Flv.aacSequenceHeader(asc));
              }
              continue;
            }
            if (out < 0) break;
            ByteBuffer b = enc.getOutputBuffer(out);
            if (b != null && info.size > 0) {
              byte[] data = new byte[info.size];
              b.position(info.offset);
              b.get(data);
              if ((info.flags & MediaCodec.BUFFER_FLAG_CODEC_CONFIG) != 0) {
                p.sendAudioConfig(Flv.aacSequenceHeader(data));
              } else {
                p.sendAudio(Flv.aacFrame(data, 0, data.length), info.presentationTimeUs / 1000);
              }
            }
            enc.releaseOutputBuffer(out, false);
          }
        }
      } catch (Exception e) {
        Log.e(TAG, "audio", e);
      } finally {
        if (rec != null) {
          try {
            rec.stop();
          } catch (IllegalStateException ignored) {
            // not recording
          }
          rec.release();
        }
        if (enc != null) {
          try {
            enc.stop();
          } catch (IllegalStateException ignored) {
            // not started
          }
          enc.release();
        }
      }
    }
  }
}
