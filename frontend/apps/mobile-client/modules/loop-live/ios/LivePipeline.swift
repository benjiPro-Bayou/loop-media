import AVFoundation
import CoreVideo
import OpenGLES
import UIKit
import VideoToolbox

protocol LivePipelineEvents: AnyObject {
  func onState(_ state: String, _ detail: String?)
}

/// Go LIVE from the iPhone camera (ADR 0049), the twin of
/// LivePipeline.java: the camera's upright, unmirrored 720x1280 picture
/// runs through the same look shader (GLSL from lookShader.ts) on the GPU,
/// is shown (mirrored for the front camera) and, once publishing, encoded
/// with VideoToolbox (H.264 Baseline) and AAC and sent over RTMP(S).
/// Reconnect and adaptive bitrate follow ADR 0048.
///
/// OpenGL ES is deprecated on iOS but still supported; it runs the very
/// shader Android and the server's parity tests use, so the look matches.
final class LivePipeline: NSObject, AVCaptureVideoDataOutputSampleBufferDelegate, AVCaptureAudioDataOutputSampleBufferDelegate, RtmpPublisherListener {
  struct Look {
    let glsl: String
    let names: [String]
    let sizes: [Int]
    let values: [Float]
  }

  static let outW = 720
  static let outH = 1280
  static let fps = 30
  static let videoBps = 2_500_000
  static let audioBps = 128_000
  static let sampleRate = 44100
  static let reconnectWindow: TimeInterval = 25 // the server waits 30 s

  let displayLayer = AVSampleBufferDisplayLayer()
  weak var events: LivePipelineEvents?

  private let session = AVCaptureSession()
  private let work = DispatchQueue(label: "loop.live.work") // capture, GL, encoder and publish state
  private let audioQueue = DispatchQueue(label: "loop.live.audio")
  private var videoInput: AVCaptureDeviceInput?
  private var audioInput: AVCaptureDeviceInput?
  private let videoOut = AVCaptureVideoDataOutput()
  private let audioOut = AVCaptureAudioDataOutput()
  private var front = true
  private var paused = false
  private var released = false
  private var started = false

  // GL
  private var gl: EAGLContext?
  private var cache: CVOpenGLESTextureCache?
  private var copyProg: GLuint = 0
  private var lookProg: GLuint = 0
  private var look: Look?
  private var lookLocs: [GLint] = []
  private var timeIndex = -1
  private var uprightTex: GLuint = 0
  private var uprightFbo: GLuint = 0
  private var lookedTex: GLuint = 0
  private var lookedFbo: GLuint = 0
  private var pool: CVPixelBufferPool?
  private let startTime = CACurrentMediaTime()

  // Publishing (work queue)
  private var pub: RtmpPublisher?
  private var encoder: VTCompressionSession?
  private var pubUrl: String?
  private var pubKey: String?
  private var wasLive = false
  private var droppedAt: TimeInterval = 0
  private var attempts = 0
  private var abr = Bitrate(max: LivePipeline.videoBps)
  private var adaptTimer: DispatchSourceTimer?
  private var retryItem: DispatchWorkItem?
  private var forceKey = false
  private let pubLock = NSLock()
  private var audioPub: RtmpPublisher? // read on the audio queue
  private var audio: AacEncoder?
  private var muted = false

  override init() {
    super.init()
    displayLayer.videoGravity = .resizeAspectFill
    work.async { self.setUp() }
  }

  // ---- Public API (any thread) ----

  func setFacing(front useFront: Bool) {
    work.async {
      guard self.front != useFront else { return }
      self.front = useFront
      self.configureCamera()
      DispatchQueue.main.async {
        self.displayLayer.setAffineTransform(useFront ? CGAffineTransform(scaleX: -1, y: 1) : .identity)
      }
    }
  }

  func setMuted(_ m: Bool) {
    audioQueue.async { self.muted = m }
  }

  func setLook(_ l: Look?) {
    work.async { self.applyLook(l) }
  }

  func setPaused(_ p: Bool) {
    work.async {
      guard self.paused != p else { return }
      self.paused = p
      if p { self.session.stopRunning() } else if !self.released { self.session.startRunning() }
    }
  }

  func publish(url: String, key: String) {
    work.async {
      guard self.pub == nil else { return }
      self.retryItem?.cancel()
      self.pubUrl = url
      self.pubKey = key
      self.wasLive = false
      self.attempts = 0
      self.abr = Bitrate(max: LivePipeline.videoBps)
      self.startPublishing()
    }
  }

  func stopPublishing() {
    work.async {
      let retrying = self.pubUrl != nil && self.pub == nil
      self.pubUrl = nil
      self.pubKey = nil
      self.retryItem?.cancel()
      guard self.pub != nil || retrying else { return }
      self.endPublishing()
      self.events?.onState("ended", nil)
    }
  }

  func release() {
    work.async {
      guard !self.released else { return }
      self.released = true
      self.pubUrl = nil
      self.retryItem?.cancel()
      self.endPublishing()
      self.session.stopRunning()
      if let g = self.gl {
        EAGLContext.setCurrent(g)
        glDeleteProgram(self.copyProg)
        if self.lookProg != 0 { glDeleteProgram(self.lookProg) }
        glDeleteTextures(1, &self.uprightTex)
        glDeleteFramebuffers(1, &self.uprightFbo)
        glDeleteTextures(1, &self.lookedTex)
        glDeleteFramebuffers(1, &self.lookedFbo)
        EAGLContext.setCurrent(nil)
      }
    }
  }

  // ---- Set-up (work queue) ----

  private func setUp() {
    guard let g = EAGLContext(api: .openGLES2) else {
      events?.onState("failed", "This phone's graphics can't run the LIVE camera")
      return
    }
    gl = g
    EAGLContext.setCurrent(g)
    CVOpenGLESTextureCacheCreate(kCFAllocatorDefault, nil, g, nil, &cache)
    copyProg = Gl.program(Gl.vertex, Gl.copyFragment) ?? 0
    (uprightTex, uprightFbo) = Gl.target(LivePipeline.outW, LivePipeline.outH)
    (lookedTex, lookedFbo) = Gl.target(LivePipeline.outW, LivePipeline.outH)
    let attrs: [String: Any] = [
      kCVPixelBufferPixelFormatTypeKey as String: kCVPixelFormatType_32BGRA,
      kCVPixelBufferWidthKey as String: LivePipeline.outW,
      kCVPixelBufferHeightKey as String: LivePipeline.outH,
      kCVPixelBufferOpenGLESCompatibilityKey as String: true,
      kCVPixelBufferIOSurfacePropertiesKey as String: [:],
    ]
    CVPixelBufferPoolCreate(kCFAllocatorDefault, nil, attrs as CFDictionary, &pool)

    session.beginConfiguration()
    session.sessionPreset = .hd1280x720
    videoOut.videoSettings = [kCVPixelBufferPixelFormatTypeKey as String: kCVPixelFormatType_32BGRA]
    videoOut.alwaysDiscardsLateVideoFrames = true
    videoOut.setSampleBufferDelegate(self, queue: work)
    if session.canAddOutput(videoOut) { session.addOutput(videoOut) }
    audioOut.setSampleBufferDelegate(self, queue: audioQueue)
    if session.canAddOutput(audioOut) { session.addOutput(audioOut) }
    if let mic = AVCaptureDevice.default(for: .audio), let input = try? AVCaptureDeviceInput(device: mic), session.canAddInput(input) {
      session.addInput(input)
      audioInput = input
    }
    session.commitConfiguration()
    configureCamera()
    if !paused { session.startRunning() }
    events?.onState("previewing", nil)
  }

  private func configureCamera() {
    session.beginConfiguration()
    if let old = videoInput { session.removeInput(old) }
    videoInput = nil
    let position: AVCaptureDevice.Position = front ? .front : .back
    guard let cam = AVCaptureDevice.default(.builtInWideAngleCamera, for: .video, position: position),
          let input = try? AVCaptureDeviceInput(device: cam), session.canAddInput(input) else {
      session.commitConfiguration()
      events?.onState("camera-error", "No camera found")
      return
    }
    session.addInput(input)
    videoInput = input
    if (try? cam.lockForConfiguration()) != nil {
      let d = CMTime(value: 1, timescale: CMTimeScale(LivePipeline.fps))
      cam.activeVideoMinFrameDuration = d
      cam.activeVideoMaxFrameDuration = d
      cam.unlockForConfiguration()
    }
    if let c = videoOut.connection(with: .video) {
      // Upright and unmirrored: viewers see the scene as it is; only the
      // preview is mirrored for the front camera.
      if #available(iOS 17.0, *) {
        if c.isVideoRotationAngleSupported(90) { c.videoRotationAngle = 90 }
      } else if c.isVideoOrientationSupported {
        c.videoOrientation = .portrait
      }
      if c.isVideoMirroringSupported {
        c.automaticallyAdjustsVideoMirroring = false
        c.isVideoMirrored = false
      }
    }
    session.commitConfiguration()
  }

  private func applyLook(_ l: Look?) {
    guard let g = gl else { return }
    EAGLContext.setCurrent(g)
    if lookProg != 0 { glDeleteProgram(lookProg) }
    lookProg = 0
    look = nil
    guard let l = l, !l.glsl.isEmpty else { return }
    guard let p = Gl.program(Gl.vertex, l.glsl) else {
      events?.onState("look-error", "This phone's graphics can't run the look")
      return
    }
    lookProg = p
    look = l
    lookLocs = l.names.map { glGetUniformLocation(p, $0) }
    timeIndex = l.names.firstIndex(of: "time") ?? -1
  }

  // ---- Frames (work queue) ----

  func captureOutput(_ output: AVCaptureOutput, didOutput sample: CMSampleBuffer, from connection: AVCaptureConnection) {
    if output === audioOut {
      audioSample(sample)
      return
    }
    guard !released, let g = gl, let cache = cache, let pool = pool, let cam = CMSampleBufferGetImageBuffer(sample) else { return }
    EAGLContext.setCurrent(g)
    let pts = CMSampleBufferGetPresentationTimeStamp(sample)
    var camTex: CVOpenGLESTexture?
    let w = CVPixelBufferGetWidth(cam)
    let h = CVPixelBufferGetHeight(cam)
    guard CVOpenGLESTextureCacheCreateTextureFromImage(kCFAllocatorDefault, cache, cam, nil, GLenum(GL_TEXTURE_2D), GL_RGBA,
                                                       GLsizei(w), GLsizei(h), GLenum(GL_BGRA), GLenum(GL_UNSIGNED_BYTE), 0, &camTex) == kCVReturnSuccess,
          let ct = camTex else { return }
    var out: CVPixelBuffer?
    guard CVPixelBufferPoolCreatePixelBuffer(kCFAllocatorDefault, pool, &out) == kCVReturnSuccess, let ob = out else { return }
    var outTex: CVOpenGLESTexture?
    guard CVOpenGLESTextureCacheCreateTextureFromImage(kCFAllocatorDefault, cache, ob, nil, GLenum(GL_TEXTURE_2D), GL_RGBA,
                                                       GLsizei(LivePipeline.outW), GLsizei(LivePipeline.outH), GLenum(GL_BGRA), GLenum(GL_UNSIGNED_BYTE), 0, &outTex) == kCVReturnSuccess,
          let ot = outTex else { return }
    var outFbo: GLuint = 0
    glGenFramebuffers(1, &outFbo)
    glBindFramebuffer(GLenum(GL_FRAMEBUFFER), outFbo)
    glFramebufferTexture2D(GLenum(GL_FRAMEBUFFER), GLenum(GL_COLOR_ATTACHMENT0), CVOpenGLESTextureGetTarget(ot), CVOpenGLESTextureGetName(ot), 0)

    // Pixel buffers keep the top row first; the shader works in GL's
    // bottom-up convention (as on Android), so the picture is flipped in
    // and out. The camera crop keeps 9:16.
    let crop = Gl.coverCrop(srcW: w, srcH: h, dstW: LivePipeline.outW, dstH: LivePipeline.outH)
    if lookProg != 0, let l = look {
      Gl.draw(copyProg, texture: CVOpenGLESTextureGetName(ct), into: uprightFbo, w: LivePipeline.outW, h: LivePipeline.outH, crop: crop, flipY: true)
      glBindFramebuffer(GLenum(GL_FRAMEBUFFER), lookedFbo)
      glViewport(0, 0, GLsizei(LivePipeline.outW), GLsizei(LivePipeline.outH))
      glUseProgram(lookProg)
      glActiveTexture(GLenum(GL_TEXTURE0))
      glBindTexture(GLenum(GL_TEXTURE_2D), uprightTex)
      glUniform1i(glGetUniformLocation(lookProg, "src"), 0)
      setUniforms(l)
      Gl.quad(lookProg)
      Gl.draw(copyProg, texture: lookedTex, into: outFbo, w: LivePipeline.outW, h: LivePipeline.outH, crop: (0, 0, 1, 1), flipY: true)
    } else {
      Gl.draw(copyProg, texture: CVOpenGLESTextureGetName(ct), into: outFbo, w: LivePipeline.outW, h: LivePipeline.outH, crop: crop, flipY: false)
    }
    glFinish()
    glDeleteFramebuffers(1, &outFbo)
    CVOpenGLESTextureCacheFlush(cache, 0)

    show(ob, pts)
    encode(ob, pts)
  }

  private func setUniforms(_ l: Look) {
    var o = 0
    for i in 0..<l.names.count {
      let n = l.sizes[i]
      let loc = lookLocs[i]
      if i == timeIndex {
        glUniform1f(loc, Float((CACurrentMediaTime() - startTime).truncatingRemainder(dividingBy: 1000)))
      } else if loc >= 0, o + n <= l.values.count {
        switch n {
        case 1: glUniform1f(loc, l.values[o])
        case 2: glUniform2f(loc, l.values[o], l.values[o + 1])
        case 3: glUniform3f(loc, l.values[o], l.values[o + 1], l.values[o + 2])
        default: glUniform4f(loc, l.values[o], l.values[o + 1], l.values[o + 2], l.values[o + 3])
        }
      }
      o += n
    }
  }

  private func show(_ buffer: CVPixelBuffer, _ pts: CMTime) {
    var fmt: CMVideoFormatDescription?
    CMVideoFormatDescriptionCreateForImageBuffer(allocator: kCFAllocatorDefault, imageBuffer: buffer, formatDescriptionOut: &fmt)
    guard let f = fmt else { return }
    var timing = CMSampleTimingInfo(duration: .invalid, presentationTimeStamp: pts, decodeTimeStamp: .invalid)
    var sb: CMSampleBuffer?
    CMSampleBufferCreateReadyWithImageBuffer(allocator: kCFAllocatorDefault, imageBuffer: buffer, formatDescription: f, sampleTiming: &timing, sampleBufferOut: &sb)
    guard let s = sb else { return }
    if let a = CMSampleBufferGetSampleAttachmentsArray(s, createIfNecessary: true), CFArrayGetCount(a) > 0 {
      let d = unsafeBitCast(CFArrayGetValueAtIndex(a, 0), to: CFMutableDictionary.self)
      CFDictionarySetValue(d, Unmanaged.passUnretained(kCMSampleAttachmentKey_DisplayImmediately).toOpaque(), Unmanaged.passUnretained(kCFBooleanTrue).toOpaque())
    }
    DispatchQueue.main.async {
      if self.displayLayer.status == .failed { self.displayLayer.flush() }
      self.displayLayer.enqueue(s)
    }
  }

  // ---- Publishing (work queue) ----

  private func startPublishing() {
    guard pub == nil, !released, let url = pubUrl, let key = pubKey else { return }
    events?.onState("connecting", nil)
    let p: RtmpPublisher
    do {
      p = try RtmpPublisher(url: url, key: key, listener: self)
    } catch {
      pubUrl = nil
      events?.onState("failed", "\(error)")
      return
    }
    pub = p
    p.setMetadata(width: LivePipeline.outW, height: LivePipeline.outH, fps: LivePipeline.fps, videoKbps: abr.current / 1000,
                  audioKbps: LivePipeline.audioBps / 1000, sampleRate: LivePipeline.sampleRate, stereo: false)
    p.sendAudioConfig(Flv.aacSequenceHeader(asc: Flv.aacConfig(sampleRate: LivePipeline.sampleRate, channels: 1)))
    guard startEncoder() else {
      endPublishing()
      events?.onState("failed", "The video encoder didn't start")
      return
    }
    pubLock.lock()
    audioPub = p
    pubLock.unlock()
    p.start()
    let t = DispatchSource.makeTimerSource(queue: work)
    t.schedule(deadline: .now() + 1, repeating: 1)
    t.setEventHandler { [weak self] in self?.adapt() }
    t.resume()
    adaptTimer = t
  }

  private func startEncoder() -> Bool {
    var s: VTCompressionSession?
    let status = VTCompressionSessionCreate(allocator: kCFAllocatorDefault, width: Int32(LivePipeline.outW), height: Int32(LivePipeline.outH),
                                            codecType: kCMVideoCodecType_H264, encoderSpecification: nil, imageBufferAttributes: nil,
                                            compressedDataAllocator: nil, outputCallback: nil, refcon: nil, compressionSessionOut: &s)
    guard status == noErr, let e = s else { return false }
    VTSessionSetProperty(e, key: kVTCompressionPropertyKey_RealTime, value: kCFBooleanTrue)
    VTSessionSetProperty(e, key: kVTCompressionPropertyKey_ProfileLevel, value: kVTProfileLevel_H264_Baseline_3_1)
    VTSessionSetProperty(e, key: kVTCompressionPropertyKey_AllowFrameReordering, value: kCFBooleanFalse) // no B-frames
    VTSessionSetProperty(e, key: kVTCompressionPropertyKey_MaxKeyFrameInterval, value: (LivePipeline.fps * 2) as CFNumber)
    VTSessionSetProperty(e, key: kVTCompressionPropertyKey_ExpectedFrameRate, value: LivePipeline.fps as CFNumber)
    VTSessionSetProperty(e, key: kVTCompressionPropertyKey_AverageBitRate, value: abr.current as CFNumber)
    VTCompressionSessionPrepareToEncodeFrames(e)
    encoder = e
    forceKey = true
    return true
  }

  private func encode(_ buffer: CVPixelBuffer, _ pts: CMTime) {
    guard let e = encoder, let p = pub else { return }
    var props: CFDictionary?
    if forceKey {
      forceKey = false
      props = [kVTEncodeFrameOptionKey_ForceKeyFrame: kCFBooleanTrue] as CFDictionary
    }
    VTCompressionSessionEncodeFrame(e, imageBuffer: buffer, presentationTimeStamp: pts, duration: .invalid, frameProperties: props,
                                    infoFlagsOut: nil) { status, _, sample in
      guard status == noErr, let s = sample, CMSampleBufferDataIsReady(s) else { return }
      LivePipeline.sendEncoded(s, to: p)
    }
  }

  private static func sendEncoded(_ s: CMSampleBuffer, to p: RtmpPublisher) {
    var key = true
    if let a = CMSampleBufferGetSampleAttachmentsArray(s, createIfNecessary: false), CFArrayGetCount(a) > 0 {
      let d = unsafeBitCast(CFArrayGetValueAtIndex(a, 0), to: CFDictionary.self) as NSDictionary
      key = !(d[kCMSampleAttachmentKey_NotSync] as? Bool ?? false)
    }
    if key, let f = CMSampleBufferGetFormatDescription(s) {
      var sps: UnsafePointer<UInt8>?
      var spsLen = 0
      var pps: UnsafePointer<UInt8>?
      var ppsLen = 0
      if CMVideoFormatDescriptionGetH264ParameterSetAtIndex(f, parameterSetIndex: 0, parameterSetPointerOut: &sps, parameterSetSizeOut: &spsLen, parameterSetCountOut: nil, nalUnitHeaderLengthOut: nil) == noErr,
         CMVideoFormatDescriptionGetH264ParameterSetAtIndex(f, parameterSetIndex: 1, parameterSetPointerOut: &pps, parameterSetSizeOut: &ppsLen, parameterSetCountOut: nil, nalUnitHeaderLengthOut: nil) == noErr,
         let sp = sps, let pp = pps,
         let header = Flv.avcSequenceHeader(sps: Array(UnsafeBufferPointer(start: sp, count: spsLen)), pps: Array(UnsafeBufferPointer(start: pp, count: ppsLen))) {
        p.sendVideoConfig(header)
      }
    }
    guard let block = CMSampleBufferGetDataBuffer(s) else { return }
    let len = CMBlockBufferGetDataLength(block)
    var data = [UInt8](repeating: 0, count: len)
    guard CMBlockBufferCopyDataBytes(block, atOffset: 0, dataLength: len, destination: &data) == noErr,
          let body = Flv.avcFrame(avcc: data, key: key) else { return }
    let ts = CMSampleBufferGetPresentationTimeStamp(s)
    p.sendVideo(body, tsMs: Int64(CMTimeGetSeconds(ts) * 1000), key: key)
  }

  private func audioSample(_ s: CMSampleBuffer) {
    pubLock.lock()
    let p = audioPub
    pubLock.unlock()
    guard let p = p else {
      audio = nil
      return
    }
    if audio == nil { audio = AacEncoder(sampleRate: LivePipeline.sampleRate, bitRate: LivePipeline.audioBps) }
    audio?.encode(s, silent: muted) { frame, tsMs in p.sendAudio(Flv.aacFrame(frame), tsMs: tsMs) }
  }

  /// Once a second: fit the encoder bitrate to what the network carries.
  private func adapt() {
    guard let p = pub, let e = encoder else { return }
    let next = abr.tick(dropped: p.framesDropped, queuedBytes: p.queuedBytes)
    guard next > 0 else { return }
    VTSessionSetProperty(e, key: kVTCompressionPropertyKey_AverageBitRate, value: next as CFNumber)
    events?.onState("bitrate", String(next / 1000))
  }

  private func endPublishing() {
    adaptTimer?.cancel()
    adaptTimer = nil
    pubLock.lock()
    audioPub = nil
    pubLock.unlock()
    if let e = encoder {
      VTCompressionSessionCompleteFrames(e, untilPresentationTimeStamp: .invalid)
      VTCompressionSessionInvalidate(e)
    }
    encoder = nil
    if let p = pub {
      pub = nil
      DispatchQueue.global().async { p.close() }
    }
  }

  /// After a drop the stream stays LIVE on the server for 30 seconds: try
  /// again with the same key, sooner at first, for up to 25 seconds.
  private func reconnectOrFail(_ reason: String) {
    let now = CACurrentMediaTime()
    guard pubUrl != nil, wasLive else {
      events?.onState("failed", reason)
      return
    }
    if droppedAt == 0 { droppedAt = now }
    let left = LivePipeline.reconnectWindow - (now - droppedAt)
    if left <= 0 {
      pubUrl = nil
      events?.onState("failed", reason)
      return
    }
    let wait = min(4.0, Double(1 << min(attempts, 2)))
    attempts += 1
    events?.onState("reconnecting", String(max(1, Int(left))))
    let item = DispatchWorkItem { [weak self] in
      guard let self = self, !self.released, self.pub == nil, self.pubUrl != nil else { return }
      self.startPublishing()
    }
    retryItem = item
    work.asyncAfter(deadline: .now() + min(wait, left), execute: item)
  }

  // ---- RtmpPublisherListener (publisher threads) ----

  func onPublishing() {
    work.async {
      self.wasLive = true
      self.attempts = 0
      self.droppedAt = 0
    }
    events?.onState("live", nil)
  }

  func onFailed(_ reason: String) {
    work.async {
      guard self.pub != nil else { return }
      self.endPublishing()
      self.reconnectOrFail(reason)
    }
  }

  func onNeedKeyframe() {
    work.async { self.forceKey = true }
  }
}
