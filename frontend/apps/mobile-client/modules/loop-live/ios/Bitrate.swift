import Foundation

/// Adaptive bitrate (ADR 0048), the same rules as Bitrate.java: a drop or
/// a growing send queue cuts the encoder bitrate by 30%, five calm seconds
/// in a row raise it by 15% up to the starting rate.
final class Bitrate {
  static let minBps = 500_000
  static let congestedBytes = 750_000
  static let calmBytes = 150_000
  static let calmSeconds = 5

  private let max: Int
  private(set) var current: Int
  private var calm = 0
  private var lastDropped = 0

  init(max: Int) {
    self.max = max
    current = max
  }

  /// Returns the new bitrate when it should change, else 0.
  func tick(dropped: Int, queuedBytes: Int) -> Int {
    let congested = dropped > lastDropped || queuedBytes > Bitrate.congestedBytes
    lastDropped = dropped
    if congested {
      calm = 0
      let next = Swift.max(Bitrate.minBps, Int(Double(current) * 0.7))
      if next == current { return 0 }
      current = next
      return next
    }
    if queuedBytes > Bitrate.calmBytes || current >= max {
      calm = 0
      return 0
    }
    calm += 1
    if calm < Bitrate.calmSeconds { return 0 }
    calm = 0
    current = Swift.min(max, Int(Double(current) * 1.15))
    return current
  }
}
