import OpenGLES

/// Small OpenGL ES 2 helpers for LivePipeline.swift (Gl.java's twin).
enum Gl {
  static let vertex = """
    attribute vec4 aPos;
    attribute vec2 aTex;
    varying vec2 vTex;
    void main() { gl_Position = aPos; vTex = aTex; }
    """

  static let copyFragment = """
    precision mediump float;
    uniform sampler2D uTex;
    varying vec2 vTex;
    void main() { gl_FragColor = texture2D(uTex, vTex); }
    """

  static func program(_ vs: String, _ fs: String) -> GLuint? {
    guard let v = shader(GLenum(GL_VERTEX_SHADER), vs), let f = shader(GLenum(GL_FRAGMENT_SHADER), fs) else { return nil }
    let p = glCreateProgram()
    glAttachShader(p, v)
    glAttachShader(p, f)
    glBindAttribLocation(p, 0, "aPos")
    glBindAttribLocation(p, 1, "aTex")
    glLinkProgram(p)
    glDeleteShader(v)
    glDeleteShader(f)
    var ok: GLint = 0
    glGetProgramiv(p, GLenum(GL_LINK_STATUS), &ok)
    if ok == 0 {
      glDeleteProgram(p)
      return nil
    }
    return p
  }

  private static func shader(_ type: GLenum, _ src: String) -> GLuint? {
    let s = glCreateShader(type)
    src.withCString { c in
      var p: UnsafePointer<GLchar>? = c
      glShaderSource(s, 1, &p, nil)
    }
    glCompileShader(s)
    var ok: GLint = 0
    glGetShaderiv(s, GLenum(GL_COMPILE_STATUS), &ok)
    if ok == 0 {
      glDeleteShader(s)
      return nil
    }
    return s
  }

  /// An RGBA texture with a framebuffer drawing into it.
  static func target(_ w: Int, _ h: Int) -> (GLuint, GLuint) {
    var tex: GLuint = 0
    glGenTextures(1, &tex)
    glBindTexture(GLenum(GL_TEXTURE_2D), tex)
    glTexImage2D(GLenum(GL_TEXTURE_2D), 0, GL_RGBA, GLsizei(w), GLsizei(h), 0, GLenum(GL_RGBA), GLenum(GL_UNSIGNED_BYTE), nil)
    params()
    var fbo: GLuint = 0
    glGenFramebuffers(1, &fbo)
    glBindFramebuffer(GLenum(GL_FRAMEBUFFER), fbo)
    glFramebufferTexture2D(GLenum(GL_FRAMEBUFFER), GLenum(GL_COLOR_ATTACHMENT0), GLenum(GL_TEXTURE_2D), tex, 0)
    return (tex, fbo)
  }

  static func params() {
    glTexParameteri(GLenum(GL_TEXTURE_2D), GLenum(GL_TEXTURE_MIN_FILTER), GL_LINEAR)
    glTexParameteri(GLenum(GL_TEXTURE_2D), GLenum(GL_TEXTURE_MAG_FILTER), GL_LINEAR)
    glTexParameteri(GLenum(GL_TEXTURE_2D), GLenum(GL_TEXTURE_WRAP_S), GL_CLAMP_TO_EDGE)
    glTexParameteri(GLenum(GL_TEXTURE_2D), GLenum(GL_TEXTURE_WRAP_T), GL_CLAMP_TO_EDGE)
  }

  /// The part of a srcW x srcH picture (u0, v0, u1, v1) that covers a
  /// dstW x dstH frame, centred.
  static func coverCrop(srcW: Int, srcH: Int, dstW: Int, dstH: Int) -> (Float, Float, Float, Float) {
    let s = Float(srcW) / Float(srcH)
    let d = Float(dstW) / Float(dstH)
    if s > d {
      let k = d / s
      return ((1 - k) / 2, 0, (1 + k) / 2, 1)
    }
    let k = s / d
    return (0, (1 - k) / 2, 1, (1 + k) / 2)
  }

  /// Copies texture into fbo with the crop; flipY turns the picture over
  /// (top-row-first pixel buffers to GL's bottom-up textures and back).
  static func draw(_ prog: GLuint, texture: GLuint, into fbo: GLuint, w: Int, h: Int, crop: (Float, Float, Float, Float), flipY: Bool) {
    glBindFramebuffer(GLenum(GL_FRAMEBUFFER), fbo)
    glViewport(0, 0, GLsizei(w), GLsizei(h))
    glUseProgram(prog)
    glActiveTexture(GLenum(GL_TEXTURE0))
    glBindTexture(GLenum(GL_TEXTURE_2D), texture)
    params()
    glUniform1i(glGetUniformLocation(prog, "uTex"), 0)
    let (u0, v0, u1, v1) = crop
    let (top, bottom) = flipY ? (v0, v1) : (v1, v0)
    quad(prog, tex: [u0, bottom, u1, bottom, u0, top, u1, top])
  }

  /// A full-frame quad; tex are the texture coordinates of its four
  /// corners (bottom-left, bottom-right, top-left, top-right).
  static func quad(_ prog: GLuint, tex: [Float] = [0, 0, 1, 0, 0, 1, 1, 1]) {
    let pos: [Float] = [-1, -1, 1, -1, -1, 1, 1, 1]
    glBindBuffer(GLenum(GL_ARRAY_BUFFER), 0)
    pos.withUnsafeBufferPointer { glVertexAttribPointer(0, 2, GLenum(GL_FLOAT), GLboolean(GL_FALSE), 0, $0.baseAddress) }
    tex.withUnsafeBufferPointer { glVertexAttribPointer(1, 2, GLenum(GL_FLOAT), GLboolean(GL_FALSE), 0, $0.baseAddress) }
    glEnableVertexAttribArray(0)
    glEnableVertexAttribArray(1)
    glDrawArrays(GLenum(GL_TRIANGLE_STRIP), 0, 4)
  }
}
