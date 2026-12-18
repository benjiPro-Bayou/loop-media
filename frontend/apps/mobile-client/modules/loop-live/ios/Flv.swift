import Foundation

/// FLV tag bodies for RTMP (port of Flv.java). VideoToolbox hands out
/// AVCC samples (4-byte NAL lengths) and parameter sets separately, so the
/// iPhone needs no Annex-B parsing; splitAnnexB is for the Linux check.
enum Flv {
  static let nalIDR: UInt8 = 5
  static let nalSPS: UInt8 = 7
  static let nalPPS: UInt8 = 8
  static let nalAUD: UInt8 = 9

  static func nalType(_ nal: [UInt8]) -> UInt8 { nal.isEmpty ? 0xff : nal[0] & 0x1f }

  /// AVC sequence header tag body (keyframe, AVC, packet type 0).
  static func avcSequenceHeader(sps: [UInt8], pps: [UInt8]) -> [UInt8]? {
    guard sps.count >= 4, !pps.isEmpty else { return nil }
    var o: [UInt8] = [0x17, 0, 0, 0, 0, 1, sps[1], sps[2], sps[3], 0xff, 0xe1]
    o += [UInt8(sps.count >> 8 & 0xff), UInt8(sps.count & 0xff)] + sps
    o += [1, UInt8(pps.count >> 8 & 0xff), UInt8(pps.count & 0xff)] + pps
    return o
  }

  /// AVC frame tag body from AVCC data (length-prefixed NAL units), as
  /// VideoToolbox writes it. Parameter sets and delimiters are dropped.
  static func avcFrame(avcc: [UInt8], key: Bool) -> [UInt8]? {
    var o: [UInt8] = [key ? 0x17 : 0x27, 1, 0, 0, 0]
    var p = 0
    while p + 4 <= avcc.count {
      let n = Int(avcc[p]) << 24 | Int(avcc[p + 1]) << 16 | Int(avcc[p + 2]) << 8 | Int(avcc[p + 3])
      guard n > 0, p + 4 + n <= avcc.count else { break }
      let t = avcc[p + 4] & 0x1f
      if t != nalSPS && t != nalPPS && t != nalAUD { o += avcc[p..<p + 4 + n] }
      p += 4 + n
    }
    return o.count > 5 ? o : nil
  }

  /// NAL units of an Annex-B byte stream, without start codes.
  static func splitAnnexB(_ b: [UInt8]) -> [[UInt8]] {
    var out: [[UInt8]] = []
    var i = 0
    var start = -1
    while i + 2 < b.count {
      if b[i] == 0, b[i + 1] == 0, b[i + 2] == 1 {
        if start >= 0 {
          var end = i
          while end > start, b[end - 1] == 0 { end -= 1 }
          out.append(Array(b[start..<end]))
        }
        i += 3
        start = i
      } else {
        i += 1
      }
    }
    if start >= 0, start < b.count { out.append(Array(b[start...])) }
    return out
  }

  /// AVCC data (4-byte lengths) from NAL units.
  static func avcc(_ nals: [[UInt8]]) -> [UInt8] {
    var o: [UInt8] = []
    for n in nals { o += [UInt8(n.count >> 24 & 0xff), UInt8(n.count >> 16 & 0xff), UInt8(n.count >> 8 & 0xff), UInt8(n.count & 0xff)] + n }
    return o
  }

  // 0xAF: AAC, 44 kHz, 16-bit, stereo flag. Readers take the real layout
  // from the AudioSpecificConfig.
  static func aacSequenceHeader(asc: [UInt8]) -> [UInt8] { [0xaf, 0] + asc }

  static func aacFrame(_ raw: [UInt8]) -> [UInt8] { [0xaf, 1] + raw }

  /// AudioSpecificConfig for AAC-LC.
  static func aacConfig(sampleRate: Int, channels: Int) -> [UInt8] {
    let rates = [96000, 88200, 64000, 48000, 44100, 32000, 24000, 22050, 16000, 12000, 11025, 8000, 7350]
    let idx = rates.firstIndex(of: sampleRate) ?? 4
    let v = 2 << 11 | idx << 7 | channels << 3
    return [UInt8(v >> 8 & 0xff), UInt8(v & 0xff)]
  }
}
