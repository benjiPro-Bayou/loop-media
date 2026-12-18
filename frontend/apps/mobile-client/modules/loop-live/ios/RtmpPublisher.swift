import Foundation

/// A small RTMP(S) publisher, a port of RtmpPublisher.java (ADR 0040,
/// ADR 0049): handshake, connect, createStream, publish, then FLV audio
/// and video messages, the way OBS speaks to OvenMediaEngine. One thread
/// connects and writes, another reads server messages. When the network
/// can't keep up, video is dropped up to the next keyframe instead of
/// letting the delay grow. Foundation only, so it is tested on Linux
/// against a real RTMP server.
protocol RtmpPublisherListener: AnyObject {
  /// The server accepted the stream; media now flows.
  func onPublishing()
  /// The stream can't go on: connect, publish or the connection failed.
  func onFailed(_ reason: String)
  /// Video was dropped to catch up; the encoder should send a keyframe.
  func onNeedKeyframe()
}

final class RtmpPublisher {
  typealias Listener = RtmpPublisherListener

  private struct Msg {
    let type: UInt8
    let cs: UInt8
    let ts: UInt32
    let body: [UInt8]
    let video: Bool
    let key: Bool
  }

  private static let chunkOut = 4096
  private static let csControl: UInt8 = 2
  private static let csCommand: UInt8 = 3
  private static let csAudio: UInt8 = 4
  private static let csVideo: UInt8 = 6
  private static let softQueue = 1_500_000
  private static let hardQueue = 6_000_000

  private let scheme: String
  private let host: String
  private let port: Int
  private let app: String
  private let key: String
  private weak var listener: Listener?
  private let timeout: TimeInterval
  private let transport: RtmpTransport

  private let lock = NSCondition()
  private var queue: [Msg] = []
  private var queued = 0
  private var publishing = false
  private var closed = false
  private var ending = false
  private var waitKey = true
  private var base: Int64 = -1
  private var videoConfig: [UInt8]?
  private var audioConfig: [UInt8]?
  private var metadata: [(String, Amf0.Value)]?
  private var streamId: UInt32 = 1
  private var dropped = 0
  private(set) var bytesSent = 0
  private var writerDone = DispatchSemaphore(value: 0)

  private let commandsLock = NSCondition()
  private var commands: [[Amf0.Value]?] = [] // nil: the server closed

  init(url: String, key: String, listener: Listener, timeout: TimeInterval = 10, transport: RtmpTransport = DefaultTransport()) throws {
    guard let u = URLComponents(string: url), let scheme = u.scheme, scheme == "rtmp" || scheme == "rtmps" else {
      throw RtmpError.message("not an RTMP URL")
    }
    let app = u.path.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
    guard let host = u.host, !host.isEmpty, !app.isEmpty else { throw RtmpError.message("RTMP URL needs a host and an application") }
    self.scheme = scheme
    self.host = host
    port = u.port ?? (scheme == "rtmps" ? 443 : 1935)
    self.app = app
    self.key = key
    self.listener = listener
    self.timeout = timeout
    self.transport = transport
  }

  func start() {
    let t = Thread { [self] in run() }
    t.name = "loop-rtmp"
    t.start()
  }

  var framesDropped: Int {
    lock.lock(); defer { lock.unlock() }
    return dropped
  }

  /// Bytes waiting to be sent (adaptive bitrate, ADR 0048).
  var queuedBytes: Int {
    lock.lock(); defer { lock.unlock() }
    return queued
  }

  /// Stream description sent as @setDataFrame onMetaData once publishing.
  func setMetadata(width: Int, height: Int, fps: Int, videoKbps: Int, audioKbps: Int, sampleRate: Int, stereo: Bool) {
    let m: [(String, Amf0.Value)] = [
      ("width", .number(Double(width))), ("height", .number(Double(height))), ("framerate", .number(Double(fps))),
      ("videocodecid", .number(7)), ("videodatarate", .number(Double(videoKbps))), ("audiocodecid", .number(10)),
      ("audiodatarate", .number(Double(audioKbps))), ("audiosamplerate", .number(Double(sampleRate))),
      ("audiosamplesize", .number(16)), ("stereo", .bool(stereo)), ("encoder", .string("Loop phone")),
    ]
    lock.lock(); defer { lock.unlock() }
    metadata = m
  }

  func sendVideoConfig(_ body: [UInt8]) {
    lock.lock(); defer { lock.unlock() }
    videoConfig = body
    if publishing { enqueue(Msg(type: 9, cs: Self.csVideo, ts: stamp(-1), body: body, video: false, key: true)) }
  }

  func sendAudioConfig(_ body: [UInt8]) {
    lock.lock(); defer { lock.unlock() }
    audioConfig = body
    if publishing { enqueue(Msg(type: 8, cs: Self.csAudio, ts: stamp(-1), body: body, video: false, key: false)) }
  }

  /// One video tag body at tsMs (a monotonic clock in ms, shared with audio).
  func sendVideo(_ body: [UInt8], tsMs: Int64, key: Bool) {
    var ask = false
    lock.lock()
    defer {
      lock.unlock()
      if ask { listener?.onNeedKeyframe() }
    }
    if !publishing || closed || ending { return }
    if waitKey && !key {
      dropped += 1
      return
    }
    if queued > Self.hardQueue || (!key && queued > Self.softQueue) {
      // Too far behind: drop queued delta frames and wait for a keyframe.
      let before = queue.count
      queue.removeAll { m in
        if m.video && !m.key {
          queued -= m.body.count
          return true
        }
        return false
      }
      dropped += before - queue.count + 1
      if !key {
        ask = !waitKey
        waitKey = true
      }
    }
    if !ask && (key || !waitKey) {
      waitKey = false
      enqueue(Msg(type: 9, cs: Self.csVideo, ts: stamp(tsMs), body: body, video: true, key: key))
    }
  }

  func sendAudio(_ body: [UInt8], tsMs: Int64) {
    lock.lock(); defer { lock.unlock() }
    if !publishing || closed || ending || waitKey { return }
    enqueue(Msg(type: 8, cs: Self.csAudio, ts: stamp(tsMs), body: body, video: false, key: false))
  }

  /// Ends the stream: tells the server it is over, then closes. Safe to
  /// call more than once.
  func close() {
    lock.lock()
    if closed || ending {
      lock.unlock()
      return
    }
    let wasPublishing = publishing
    if !publishing {
      closed = true
      lock.broadcast()
    } else {
      ending = true
      queue.removeAll()
      queued = 0
      let a = Amf0.Writer()
      a.string("FCUnpublish").number(6).null().string(key)
      enqueue(Msg(type: 20, cs: Self.csCommand, ts: 0, body: a.bytes, video: false, key: false))
      let b = Amf0.Writer()
      b.string("deleteStream").number(7).null().number(Double(streamId))
      enqueue(Msg(type: 20, cs: Self.csCommand, ts: 0, body: b.bytes, video: false, key: false))
    }
    lock.unlock()
    if wasPublishing { _ = writerDone.wait(timeout: .now() + 1.5) }
    shut()
  }

  private func shut() {
    lock.lock()
    closed = true
    queue.removeAll()
    lock.broadcast()
    lock.unlock()
    transport.close()
    commandsLock.lock()
    commands.append(nil)
    commandsLock.signal()
    commandsLock.unlock()
  }

  // Timestamps start at 0 with the first frame sent after publishing.
  private func stamp(_ tsMs: Int64) -> UInt32 {
    if tsMs < 0 { return 0 } // sequence headers
    if base < 0 { base = tsMs }
    return UInt32(max(0, tsMs - base) & 0xffff_ffff)
  }

  // Caller holds lock.
  private func enqueue(_ m: Msg) {
    queue.append(m)
    queued += m.body.count
    lock.broadcast()
  }

  private func failed(_ reason: String) {
    lock.lock()
    let was = closed || ending
    closed = true
    lock.broadcast()
    lock.unlock()
    if !was { listener?.onFailed(reason) }
  }

  // ---- Writer thread ----

  private var out: [UInt8] = []

  private func flush() throws {
    if out.isEmpty { return }
    let b = out
    out.removeAll(keepingCapacity: true)
    try transport.write(b)
    bytesSent += b.count
  }

  private func run() {
    defer {
      writerDone.signal()
      shut()
    }
    do {
      try transport.open(host: host, port: port, tls: scheme == "rtmps", timeout: timeout)
      lock.lock()
      let stop = closed
      lock.unlock()
      if stop { return }
      let input = Input(transport)
      try handshake(input)
      let reader = Thread { [self] in readLoop(input) }
      reader.name = "loop-rtmp-read"
      reader.start()
      try negotiate()
      try pump()
    } catch {
      failed("\(error)")
    }
  }

  // Simple handshake: C0+C1, read S0+S1+S2, echo S1 as C2.
  private func handshake(_ input: Input) throws {
    var c1 = [UInt8](repeating: 0, count: 1536)
    for i in 8..<1536 { c1[i] = UInt8.random(in: 0...255) }
    out = [3] + c1
    try flush()
    let v = try input.u8()
    if v != 3 { throw RtmpError.message("RTMP version \(v) not supported") }
    let s1 = try input.bytes(1536)
    _ = try input.bytes(1536) // S2
    out = s1
    try flush()
  }

  private func negotiate() throws {
    let size = UInt32(Self.chunkOut)
    write(Msg(type: 1, cs: Self.csControl, ts: 0, body: be32(size), video: false, key: false), sid: 0)
    let tcUrl = "\(scheme)://\(host)\(port == (scheme == "rtmps" ? 443 : 1935) ? "" : ":\(port)")/\(app)"
    let c = Amf0.Writer()
    c.string("connect").number(1).object([
      ("app", .string(app)), ("type", .string("nonprivate")), ("flashVer", .string("FMLE/3.0 (compatible; Loop)")), ("tcUrl", .string(tcUrl)),
    ])
    command(c.bytes, sid: 0)
    try flush()
    _ = try expectResult(1, "connect")
    let r = Amf0.Writer()
    r.string("releaseStream").number(2).null().string(key)
    command(r.bytes, sid: 0)
    let f = Amf0.Writer()
    f.string("FCPublish").number(3).null().string(key)
    command(f.bytes, sid: 0)
    let cs = Amf0.Writer()
    cs.string("createStream").number(4).null()
    command(cs.bytes, sid: 0)
    try flush()
    let created = try expectResult(4, "createStream")
    let sid = created.count > 3 ? UInt32(created[3].number ?? 1) : 1
    lock.lock()
    streamId = sid
    lock.unlock()
    let p = Amf0.Writer()
    p.string("publish").number(5).null().string(key).string("live")
    command(p.bytes, sid: sid)
    try flush()
    let deadline = Date().addingTimeInterval(timeout)
    while true {
      let c = try nextCommand(deadline, "publish")
      guard let name = c.first?.string else { continue }
      if name == "onStatus" {
        let info = c.count > 3 ? c[3] : nil
        let code = info?["code"]?.string ?? ""
        if code == "NetStream.Publish.Start" { break }
        if info?["level"]?.string == "error" { throw RtmpError.message("server refused the stream (\(code))") }
      } else if name == "_error" {
        throw RtmpError.message("server refused the stream")
      }
    }
    lock.lock()
    if closed {
      lock.unlock()
      return
    }
    publishing = true
    if let m = metadata {
      let w = Amf0.Writer()
      w.string("@setDataFrame").string("onMetaData").ecmaArray(m)
      enqueue(Msg(type: 18, cs: Self.csAudio, ts: 0, body: w.bytes, video: false, key: false))
    }
    if let v = videoConfig { enqueue(Msg(type: 9, cs: Self.csVideo, ts: 0, body: v, video: false, key: true)) }
    if let a = audioConfig { enqueue(Msg(type: 8, cs: Self.csAudio, ts: 0, body: a, video: false, key: false)) }
    lock.unlock()
    listener?.onPublishing()
    listener?.onNeedKeyframe()
  }

  private func expectResult(_ tid: Int, _ what: String) throws -> [Amf0.Value] {
    let deadline = Date().addingTimeInterval(timeout)
    while true {
      let c = try nextCommand(deadline, what)
      guard c.count >= 2, let n = c[1].number, Int(n) == tid, let name = c[0].string else { continue }
      if name == "_result" { return c }
      if name == "_error" {
        let desc = c.count > 3 ? c[3]["description"]?.string ?? what : what
        throw RtmpError.message("server refused \(what): \(desc)")
      }
    }
  }

  private func nextCommand(_ deadline: Date, _ what: String) throws -> [Amf0.Value] {
    commandsLock.lock()
    defer { commandsLock.unlock() }
    while commands.isEmpty {
      if !commandsLock.wait(until: deadline) { throw RtmpError.message("no answer to \(what)") }
    }
    guard let c = commands.removeFirst() else { throw RtmpError.message("server closed the connection") }
    return c
  }

  private func command(_ body: [UInt8], sid: UInt32) {
    write(Msg(type: 20, cs: Self.csCommand, ts: 0, body: body, video: false, key: false), sid: sid)
  }

  private func pump() throws {
    while true {
      lock.lock()
      while queue.isEmpty && !closed && !ending { _ = lock.wait(until: Date().addingTimeInterval(0.5)) }
      if closed {
        lock.unlock()
        return
      }
      if queue.isEmpty {
        lock.unlock()
        try flush()
        return // ending: the goodbye commands are out
      }
      let m = queue.removeFirst()
      queued -= m.body.count
      let sid = streamId
      lock.unlock()
      write(m, sid: m.type <= 6 ? 0 : sid) // protocol control goes on stream 0
      lock.lock()
      let more = !queue.isEmpty
      lock.unlock()
      if !more || out.count > 64 * 1024 { try flush() }
    }
  }

  // Each message: a type-0 header, then type-3 headers between chunks.
  private func write(_ m: Msg, sid: UInt32) {
    let ext = m.ts >= 0xffffff
    let ts = ext ? 0xffffff : m.ts
    let n = m.body.count
    out += [m.cs & 0x3f, UInt8(ts >> 16 & 0xff), UInt8(ts >> 8 & 0xff), UInt8(ts & 0xff),
            UInt8(n >> 16 & 0xff), UInt8(n >> 8 & 0xff), UInt8(n & 0xff), m.type,
            UInt8(sid & 0xff), UInt8(sid >> 8 & 0xff), UInt8(sid >> 16 & 0xff), UInt8(sid >> 24 & 0xff)]
    if ext { out += be32(m.ts) }
    var p = 0
    while p < n {
      if p > 0 {
        out.append(0xc0 | (m.cs & 0x3f))
        if ext { out += be32(m.ts) }
      }
      let len = min(Self.chunkOut, n - p)
      out += m.body[p..<p + len]
      p += len
    }
  }

  private func be32(_ v: UInt32) -> [UInt8] { [UInt8(v >> 24 & 0xff), UInt8(v >> 16 & 0xff), UInt8(v >> 8 & 0xff), UInt8(v & 0xff)] }

  // ---- Reader thread ----

  private final class Input {
    let t: RtmpTransport
    var buf: [UInt8] = []
    var pos = 0
    var received = 0
    init(_ t: RtmpTransport) { self.t = t }

    func u8() throws -> UInt8 {
      if pos >= buf.count {
        buf = try t.read(max: 16 * 1024)
        pos = 0
      }
      pos += 1
      received += 1
      return buf[pos - 1]
    }

    func un(_ n: Int) throws -> Int {
      var v = 0
      for _ in 0..<n { v = v << 8 | Int(try u8()) }
      return v
    }

    func bytes(_ n: Int) throws -> [UInt8] {
      var o: [UInt8] = []
      o.reserveCapacity(n)
      while o.count < n {
        if pos >= buf.count {
          buf = try t.read(max: max(16 * 1024, n - o.count))
          pos = 0
        }
        let k = min(n - o.count, buf.count - pos)
        o += buf[pos..<pos + k]
        pos += k
        received += k
      }
      return o
    }
  }

  private final class Chunk {
    var ts = 0
    var delta = 0
    var len = 0
    var type: UInt8 = 0
    var ext = false
    var buf: [UInt8]?
  }

  private func readLoop(_ input: Input) {
    var chunkIn = 128
    var windowIn = 2_500_000
    var acked = 0
    var chunks: [Int: Chunk] = [:]
    do {
      while true {
        let b0 = try input.u8()
        let fmt = b0 >> 6
        var cs = Int(b0 & 0x3f)
        if cs == 0 { cs = 64 + Int(try input.u8()) } else if cs == 1 { cs = 64 + Int(try input.u8()) + Int(try input.u8()) * 256 }
        let c = chunks[cs] ?? Chunk()
        chunks[cs] = c
        let starting = c.buf == nil
        if fmt <= 2 {
          var t = try input.un(3)
          if fmt <= 1 {
            c.len = try input.un(3)
            c.type = try input.u8()
          }
          if fmt == 0 { _ = try input.bytes(4) } // message stream id
          c.ext = t == 0xffffff
          if c.ext { t = try input.un(4) }
          if fmt == 0 {
            c.ts = t
            c.delta = 0
          } else {
            c.delta = t
            c.ts += t
          }
        } else {
          if c.ext { _ = try input.un(4) }
          if starting { c.ts += c.delta }
        }
        if c.buf == nil { c.buf = [] }
        let n = min(chunkIn, c.len - c.buf!.count)
        c.buf! += try input.bytes(n)
        if c.buf!.count >= c.len {
          let body = c.buf!
          c.buf = nil
          switch c.type {
          case 1 where body.count >= 4: chunkIn = Int(body[0] & 0x7f) << 24 | Int(body[1]) << 16 | Int(body[2]) << 8 | Int(body[3])
          case 5 where body.count >= 4: windowIn = Int(body[0]) << 24 | Int(body[1]) << 16 | Int(body[2]) << 8 | Int(body[3])
          case 6 where body.count >= 4: control(5, UInt32(body[0]) << 24 | UInt32(body[1]) << 16 | UInt32(body[2]) << 8 | UInt32(body[3]))
          case 4 where body.count >= 6 && body[0] == 0 && body[1] == 6:
            controlRaw(4, [0, 7] + body[2..<6]) // ping -> pong
          case 20: pushCommand(Amf0.decode(body))
          case 17 where body.count > 1: pushCommand(Amf0.decode(Array(body[1...])))
          default: break
          }
        }
        if input.received - acked >= windowIn {
          acked = input.received
          control(3, UInt32(truncatingIfNeeded: input.received))
        }
      }
    } catch {
      commandsLock.lock()
      commands.append(nil)
      commandsLock.signal()
      commandsLock.unlock()
      failed("connection lost")
    }
  }

  private func pushCommand(_ c: [Amf0.Value]) {
    commandsLock.lock()
    commands.append(c)
    commandsLock.signal()
    commandsLock.unlock()
  }

  // Control replies go through the media queue so writes never interleave.
  private func control(_ type: UInt8, _ value: UInt32) { controlRaw(type, be32(value)) }

  private func controlRaw(_ type: UInt8, _ body: [UInt8]) {
    lock.lock(); defer { lock.unlock() }
    if closed { return }
    queue.insert(Msg(type: type, cs: Self.csControl, ts: 0, body: body, video: false, key: false), at: 0)
    queued += body.count
    lock.broadcast()
  }
}
