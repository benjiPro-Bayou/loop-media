package expo.modules.looplive;

import android.opengl.EGL14;
import android.opengl.EGLConfig;
import android.opengl.EGLContext;
import android.opengl.EGLDisplay;
import android.opengl.EGLExt;
import android.opengl.EGLSurface;
import android.opengl.GLES11Ext;
import android.opengl.GLES20;
import android.view.Surface;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.FloatBuffer;

/** EGL and GLES 2 helpers for the LIVE pipeline (one context, one thread). */
final class Gl {
  private static final int EGL_RECORDABLE_ANDROID = 0x3142;

  EGLDisplay display = EGL14.EGL_NO_DISPLAY;
  EGLContext context = EGL14.EGL_NO_CONTEXT;
  EGLConfig config;
  private EGLSurface pbuffer = EGL14.EGL_NO_SURFACE;

  void init() {
    display = EGL14.eglGetDisplay(EGL14.EGL_DEFAULT_DISPLAY);
    int[] v = new int[2];
    if (!EGL14.eglInitialize(display, v, 0, v, 1)) throw new IllegalStateException("eglInitialize failed");
    int[] attrs = {
      EGL14.EGL_RED_SIZE, 8, EGL14.EGL_GREEN_SIZE, 8, EGL14.EGL_BLUE_SIZE, 8, EGL14.EGL_ALPHA_SIZE, 8,
      EGL14.EGL_RENDERABLE_TYPE, EGL14.EGL_OPENGL_ES2_BIT,
      EGL14.EGL_SURFACE_TYPE, EGL14.EGL_WINDOW_BIT | EGL14.EGL_PBUFFER_BIT,
      EGL_RECORDABLE_ANDROID, 1,
      EGL14.EGL_NONE
    };
    EGLConfig[] configs = new EGLConfig[1];
    int[] n = new int[1];
    if (!EGL14.eglChooseConfig(display, attrs, 0, configs, 0, 1, n, 0) || n[0] == 0) throw new IllegalStateException("no EGL config");
    config = configs[0];
    context = EGL14.eglCreateContext(display, config, EGL14.EGL_NO_CONTEXT, new int[] {EGL14.EGL_CONTEXT_CLIENT_VERSION, 2, EGL14.EGL_NONE}, 0);
    if (context == EGL14.EGL_NO_CONTEXT) throw new IllegalStateException("eglCreateContext failed");
    pbuffer = EGL14.eglCreatePbufferSurface(display, config, new int[] {EGL14.EGL_WIDTH, 1, EGL14.EGL_HEIGHT, 1, EGL14.EGL_NONE}, 0);
    makeCurrent(pbuffer);
  }

  EGLSurface windowSurface(Surface s) {
    EGLSurface e = EGL14.eglCreateWindowSurface(display, config, s, new int[] {EGL14.EGL_NONE}, 0);
    if (e == null || e == EGL14.EGL_NO_SURFACE) throw new IllegalStateException("eglCreateWindowSurface failed");
    return e;
  }

  void makeCurrent(EGLSurface s) {
    if (!EGL14.eglMakeCurrent(display, s, s, context)) throw new IllegalStateException("eglMakeCurrent failed");
  }

  void makeOffscreen() {
    makeCurrent(pbuffer);
  }

  boolean swap(EGLSurface s, long ptsNanos) {
    if (ptsNanos >= 0) EGLExt.eglPresentationTimeANDROID(display, s, ptsNanos);
    return EGL14.eglSwapBuffers(display, s);
  }

  void destroy(EGLSurface s) {
    if (s != null && s != EGL14.EGL_NO_SURFACE) EGL14.eglDestroySurface(display, s);
  }

  void release() {
    if (display == EGL14.EGL_NO_DISPLAY) return;
    EGL14.eglMakeCurrent(display, EGL14.EGL_NO_SURFACE, EGL14.EGL_NO_SURFACE, EGL14.EGL_NO_CONTEXT);
    destroy(pbuffer);
    EGL14.eglDestroyContext(display, context);
    EGL14.eglReleaseThread();
    EGL14.eglTerminate(display);
    display = EGL14.EGL_NO_DISPLAY;
  }

  static int program(String vertex, String fragment) {
    int vs = shader(GLES20.GL_VERTEX_SHADER, vertex);
    int fs = shader(GLES20.GL_FRAGMENT_SHADER, fragment);
    int p = GLES20.glCreateProgram();
    GLES20.glAttachShader(p, vs);
    GLES20.glAttachShader(p, fs);
    GLES20.glBindAttribLocation(p, 0, "aPos");
    GLES20.glBindAttribLocation(p, 1, "aTex");
    GLES20.glLinkProgram(p);
    int[] ok = new int[1];
    GLES20.glGetProgramiv(p, GLES20.GL_LINK_STATUS, ok, 0);
    GLES20.glDeleteShader(vs);
    GLES20.glDeleteShader(fs);
    if (ok[0] == 0) {
      String log = GLES20.glGetProgramInfoLog(p);
      GLES20.glDeleteProgram(p);
      throw new IllegalStateException("link failed: " + log);
    }
    return p;
  }

  private static int shader(int type, String src) {
    int s = GLES20.glCreateShader(type);
    GLES20.glShaderSource(s, src);
    GLES20.glCompileShader(s);
    int[] ok = new int[1];
    GLES20.glGetShaderiv(s, GLES20.GL_COMPILE_STATUS, ok, 0);
    if (ok[0] == 0) {
      String log = GLES20.glGetShaderInfoLog(s);
      GLES20.glDeleteShader(s);
      throw new IllegalStateException("shader compile failed: " + log);
    }
    return s;
  }

  static int oesTexture() {
    int[] t = new int[1];
    GLES20.glGenTextures(1, t, 0);
    GLES20.glBindTexture(GLES11Ext.GL_TEXTURE_EXTERNAL_OES, t[0]);
    GLES20.glTexParameteri(GLES11Ext.GL_TEXTURE_EXTERNAL_OES, GLES20.GL_TEXTURE_MIN_FILTER, GLES20.GL_LINEAR);
    GLES20.glTexParameteri(GLES11Ext.GL_TEXTURE_EXTERNAL_OES, GLES20.GL_TEXTURE_MAG_FILTER, GLES20.GL_LINEAR);
    GLES20.glTexParameteri(GLES11Ext.GL_TEXTURE_EXTERNAL_OES, GLES20.GL_TEXTURE_WRAP_S, GLES20.GL_CLAMP_TO_EDGE);
    GLES20.glTexParameteri(GLES11Ext.GL_TEXTURE_EXTERNAL_OES, GLES20.GL_TEXTURE_WRAP_T, GLES20.GL_CLAMP_TO_EDGE);
    return t[0];
  }

  /** A colour texture with a framebuffer around it. */
  static final class Target {
    final int tex;
    final int fbo;
    final int w;
    final int h;

    Target(int w, int h) {
      this.w = w;
      this.h = h;
      int[] t = new int[1];
      GLES20.glGenTextures(1, t, 0);
      tex = t[0];
      GLES20.glBindTexture(GLES20.GL_TEXTURE_2D, tex);
      GLES20.glTexImage2D(GLES20.GL_TEXTURE_2D, 0, GLES20.GL_RGBA, w, h, 0, GLES20.GL_RGBA, GLES20.GL_UNSIGNED_BYTE, null);
      GLES20.glTexParameteri(GLES20.GL_TEXTURE_2D, GLES20.GL_TEXTURE_MIN_FILTER, GLES20.GL_LINEAR);
      GLES20.glTexParameteri(GLES20.GL_TEXTURE_2D, GLES20.GL_TEXTURE_MAG_FILTER, GLES20.GL_LINEAR);
      GLES20.glTexParameteri(GLES20.GL_TEXTURE_2D, GLES20.GL_TEXTURE_WRAP_S, GLES20.GL_CLAMP_TO_EDGE);
      GLES20.glTexParameteri(GLES20.GL_TEXTURE_2D, GLES20.GL_TEXTURE_WRAP_T, GLES20.GL_CLAMP_TO_EDGE);
      GLES20.glGenFramebuffers(1, t, 0);
      fbo = t[0];
      GLES20.glBindFramebuffer(GLES20.GL_FRAMEBUFFER, fbo);
      GLES20.glFramebufferTexture2D(GLES20.GL_FRAMEBUFFER, GLES20.GL_COLOR_ATTACHMENT0, GLES20.GL_TEXTURE_2D, tex, 0);
      int status = GLES20.glCheckFramebufferStatus(GLES20.GL_FRAMEBUFFER);
      GLES20.glBindFramebuffer(GLES20.GL_FRAMEBUFFER, 0);
      if (status != GLES20.GL_FRAMEBUFFER_COMPLETE) throw new IllegalStateException("framebuffer incomplete " + status);
    }

    void bind() {
      GLES20.glBindFramebuffer(GLES20.GL_FRAMEBUFFER, fbo);
      GLES20.glViewport(0, 0, w, h);
    }

    void release() {
      GLES20.glDeleteFramebuffers(1, new int[] {fbo}, 0);
      GLES20.glDeleteTextures(1, new int[] {tex}, 0);
    }
  }

  /** Full-screen quad: x, y positions and s, t texture coordinates. */
  static FloatBuffer quad(float[] st) {
    float[] v = {
      -1, -1, st[0], st[1],
      1, -1, st[2], st[3],
      -1, 1, st[4], st[5],
      1, 1, st[6], st[7],
    };
    FloatBuffer b = ByteBuffer.allocateDirect(v.length * 4).order(ByteOrder.nativeOrder()).asFloatBuffer();
    b.put(v).position(0);
    return b;
  }

  static void drawQuad(FloatBuffer q) {
    q.position(0);
    GLES20.glVertexAttribPointer(0, 2, GLES20.GL_FLOAT, false, 16, q);
    GLES20.glEnableVertexAttribArray(0);
    q.position(2);
    GLES20.glVertexAttribPointer(1, 2, GLES20.GL_FLOAT, false, 16, q);
    GLES20.glEnableVertexAttribArray(1);
    GLES20.glDrawArrays(GLES20.GL_TRIANGLE_STRIP, 0, 4);
  }
}
