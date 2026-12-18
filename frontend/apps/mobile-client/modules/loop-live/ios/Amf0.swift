import Foundation

/// The AMF0 subset RTMP commands use (port of Amf0.java): numbers,
/// booleans, strings, null, objects and ECMA arrays.
enum Amf0 {
  enum Value: Equatable {
    case number(Double)
    case bool(Bool)
    case string(String)
    case null
    case object([(String, Value)])
    case array([Value])

    static func == (a: Value, b: Value) -> Bool {
      switch (a, b) {
      case let (.number(x), .number(y)): return x == y
      case let (.bool(x), .bool(y)): return x == y
      case let (.string(x), .string(y)): return x == y
      case (.null, .null): return true
      case let (.array(x), .array(y)): return x == y
      case let (.object(x), .object(y)):
        return x.count == y.count && zip(x, y).allSatisfy { $0.0 == $1.0 && $0.1 == $1.1 }
      default: return false
      }
    }

    var string: String? { if case let .string(s) = self { return s } else { return nil } }
    var number: Double? { if case let .number(n) = self { return n } else { return nil } }
    subscript(key: String) -> Value? {
      if case let .object(props) = self { return props.first { $0.0 == key }?.1 }
      return nil
    }
  }

  final class Writer {
    private(set) var bytes: [UInt8] = []

    @discardableResult func number(_ v: Double) -> Writer {
      bytes.append(0x00)
      let bits = v.bitPattern
      for i in (0..<8).reversed() { bytes.append(UInt8((bits >> (UInt64(i) * 8)) & 0xff)) }
      return self
    }

    @discardableResult func bool(_ v: Bool) -> Writer {
      bytes += [0x01, v ? 1 : 0]
      return self
    }

    @discardableResult func string(_ s: String) -> Writer {
      bytes.append(0x02)
      raw(s)
      return self
    }

    @discardableResult func null() -> Writer {
      bytes.append(0x05)
      return self
    }

    @discardableResult func object(_ props: [(String, Value)]) -> Writer {
      bytes.append(0x03)
      self.props(props)
      return self
    }

    /// ECMA array, as onMetaData uses.
    @discardableResult func ecmaArray(_ props: [(String, Value)]) -> Writer {
      bytes.append(0x08)
      let n = UInt32(props.count)
      bytes += [UInt8(n >> 24 & 0xff), UInt8(n >> 16 & 0xff), UInt8(n >> 8 & 0xff), UInt8(n & 0xff)]
      self.props(props)
      return self
    }

    @discardableResult func value(_ v: Value) -> Writer {
      switch v {
      case let .number(n): number(n)
      case let .bool(b): bool(b)
      case let .string(s): string(s)
      case .null: null()
      case let .object(p): object(p)
      case let .array(a):
        bytes.append(0x0a)
        let n = UInt32(a.count)
        bytes += [UInt8(n >> 24 & 0xff), UInt8(n >> 16 & 0xff), UInt8(n >> 8 & 0xff), UInt8(n & 0xff)]
        for e in a { value(e) }
      }
      return self
    }

    private func props(_ props: [(String, Value)]) {
      for (k, v) in props {
        raw(k)
        value(v)
      }
      bytes += [0, 0, 0x09]
    }

    private func raw(_ s: String) {
      let b = Array(s.utf8)
      bytes += [UInt8(b.count >> 8 & 0xff), UInt8(b.count & 0xff)]
      bytes += b
    }
  }

  /// Decodes every value in a command body; an unknown type or a short
  /// body ends decoding (commands only need the leading values).
  static func decode(_ b: [UInt8]) -> [Value] {
    var out: [Value] = []
    var p = 0
    while p < b.count, let v = read(b, &p) { out.append(v) }
    return out
  }

  private static func read(_ b: [UInt8], _ p: inout Int) -> Value? {
    guard p < b.count else { return nil }
    let t = b[p]
    p += 1
    switch t {
    case 0x00:
      guard p + 8 <= b.count else { return nil }
      var bits: UInt64 = 0
      for i in 0..<8 { bits = bits << 8 | UInt64(b[p + i]) }
      p += 8
      return .number(Double(bitPattern: bits))
    case 0x01:
      guard p < b.count else { return nil }
      p += 1
      return .bool(b[p - 1] != 0)
    case 0x02:
      return str(b, &p).map { .string($0) }
    case 0x03:
      return obj(b, &p).map { .object($0) }
    case 0x05, 0x06:
      return .null
    case 0x08:
      p += 4
      return obj(b, &p).map { .object($0) }
    case 0x0a:
      guard p + 4 <= b.count else { return nil }
      let n = Int(b[p]) << 24 | Int(b[p + 1]) << 16 | Int(b[p + 2]) << 8 | Int(b[p + 3])
      p += 4
      var a: [Value] = []
      for _ in 0..<n {
        guard let v = read(b, &p) else { return nil }
        a.append(v)
      }
      return .array(a)
    default:
      return nil
    }
  }

  private static func str(_ b: [UInt8], _ p: inout Int) -> String? {
    guard p + 2 <= b.count else { return nil }
    let n = Int(b[p]) << 8 | Int(b[p + 1])
    p += 2
    guard p + n <= b.count else { return nil }
    let s = String(decoding: b[p..<p + n], as: UTF8.self)
    p += n
    return s
  }

  private static func obj(_ b: [UInt8], _ p: inout Int) -> [(String, Value)]? {
    var m: [(String, Value)] = []
    while true {
      guard let k = str(b, &p) else { return nil }
      if k.isEmpty, p < b.count, b[p] == 0x09 {
        p += 1
        return m
      }
      guard let v = read(b, &p) else { return nil }
      m.append((k, v))
    }
  }
}
