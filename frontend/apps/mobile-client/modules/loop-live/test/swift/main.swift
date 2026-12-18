// Linux check of the iPhone's RTMP publisher (ios/RtmpPublisher.swift,
// ADR 0049), the Swift twin of RtmpPublishCheck.java: streams an H.264
// Annex-B file and an AAC ADTS file to a real RTMP server in real time,
// the way LivePipeline.swift feeds VideoToolbox and AAC output. Also
// checks Bitrate.swift and Amf0.swift.
// Usage: rtmp-check url key video.h264 audio.aac fps
import Foundation

func check(_ ok: Bool, _ what: String) {
  if !ok {
    print("FAIL: \(what)")
    exit(1)
  }
}

// Bitrate: same cases as BitrateCheck.java.
let b = Bitrate(max: 2_500_000)
check(b.tick(dropped: 0, queuedBytes: 0) == 0, "calm at max")
check(b.tick(dropped: 3, queuedBytes: 0) == 1_750_000, "drop cuts 30%")
check(b.tick(dropped: 3, queuedBytes: 900_000) == 1_225_000, "queue cuts 30%")
for _ in 0..<20 { _ = b.tick(dropped: 3, queuedBytes: 900_000) }
check(b.current == Bitrate.minBps, "floor")
for _ in 0..<4 { check(b.tick(dropped: 3, queuedBytes: 0) == 0, "not yet calm") }
check(b.tick(dropped: 3, queuedBytes: 0) == 575_000, "five calm seconds raise 15%")
for _ in 0..<200 { _ = b.tick(dropped: 3, queuedBytes: 0) }
check(b.current == 2_500_000, "back to max")

// AMF0 round trip.
let w = Amf0.Writer()
w.string("_result").number(4).null().object([("code", .string("NetStream.Publish.Start")), ("n", .number(1.5))])
let d = Amf0.decode(w.bytes)
check(d.count == 4 && d[0].string == "_result" && d[1].number == 4 && d[3]["code"]?.string == "NetStream.Publish.Start", "AMF0 round trip \(d)")
check(Flv.aacConfig(sampleRate: 44100, channels: 1) == [0x12, 0x08], "AAC config")
print("Bitrate, AMF0 and FLV OK")

let a = CommandLine.arguments
guard a.count == 6 else { exit(0) }
let video = [UInt8](try Data(contentsOf: URL(fileURLWithPath: a[3])))
let audio = [UInt8](try Data(contentsOf: URL(fileURLWithPath: a[4])))
let fps = Int(a[5])!

var units: [[[UInt8]]] = []
var sps: [UInt8]?
var pps: [UInt8]?
for n in Flv.splitAnnexB(video) {
  let t = Flv.nalType(n)
  if t == Flv.nalSPS && sps == nil { sps = n }
  if t == Flv.nalPPS && pps == nil { pps = n }
  if t == Flv.nalAUD || units.isEmpty { units.append([]) }
  units[units.count - 1].append(n)
}
check(sps != nil && pps != nil, "SPS/PPS")

var frames: [Range<Int>] = []
var p = 0
while p + 7 <= audio.count {
  check(audio[p] == 0xff && audio[p + 1] & 0xf0 == 0xf0, "ADTS at \(p)")
  let head = audio[p + 1] & 1 == 0 ? 9 : 7
  let len = Int(audio[p + 3] & 3) << 11 | Int(audio[p + 4]) << 3 | Int(audio[p + 5] & 0xe0) >> 5
  frames.append(p + head..<p + len)
  p += len
}

final class L: RtmpPublisherListener {
  let up = DispatchSemaphore(value: 0)
  var failure: String?
  func onPublishing() { up.signal() }
  func onFailed(_ reason: String) {
    failure = reason
    up.signal()
  }
  func onNeedKeyframe() {}
}
let l = L()
let pub = try RtmpPublisher(url: a[1], key: a[2], listener: l)
pub.setMetadata(width: 720, height: 1280, fps: fps, videoKbps: 2500, audioKbps: 128, sampleRate: 44100, stereo: false)
pub.sendVideoConfig(Flv.avcSequenceHeader(sps: sps!, pps: pps!)!)
pub.sendAudioConfig(Flv.aacSequenceHeader(asc: Flv.aacConfig(sampleRate: 44100, channels: 1)))
pub.start()
check(l.up.wait(timeout: .now() + 15) == .success, "publish timed out")
check(l.failure == nil, "publish failed: \(l.failure ?? "")")

let t0 = Date()
var vi = 0
var ai = 0
while vi < units.count || ai < frames.count {
  let vts = vi < units.count ? Int64(vi * 1000 / fps) : Int64.max
  let ats = ai < frames.count ? Int64(ai * 1024 * 1000 / 44100) : Int64.max
  let ts = min(vts, ats)
  let wait = Double(ts) / 1000 - Date().timeIntervalSince(t0)
  if wait > 0 { Thread.sleep(forTimeInterval: wait) }
  if vts <= ats {
    let u = units[vi]
    vi += 1
    let key = u.contains { Flv.nalType($0) == Flv.nalIDR }
    if let body = Flv.avcFrame(avcc: Flv.avcc(u), key: key) { pub.sendVideo(body, tsMs: 10_000 + vts, key: key) }
  } else {
    pub.sendAudio(Flv.aacFrame(Array(audio[frames[ai]])), tsMs: 10_000 + ats)
    ai += 1
  }
  check(l.failure == nil, "stream failed: \(l.failure ?? "")")
}
Thread.sleep(forTimeInterval: 0.5)
print("sent \(units.count) video and \(frames.count) audio frames, \(pub.bytesSent) bytes, dropped \(pub.framesDropped)")
pub.close()
