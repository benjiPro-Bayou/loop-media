import Foundation
#if canImport(Network)
import Network
#elseif canImport(Glibc)
import Glibc
#endif

enum RtmpError: Error, CustomStringConvertible {
  case message(String)
  var description: String { if case let .message(m) = self { return m } else { return "RTMP error" } }
}

/// A blocking byte pipe to the ingest. The publisher runs its own threads,
/// so blocking calls keep the port close to RtmpPublisher.java.
protocol RtmpTransport: AnyObject {
  func open(host: String, port: Int, tls: Bool, timeout: TimeInterval) throws
  /// Sends all of data.
  func write(_ data: [UInt8]) throws
  /// Returns 1 to max bytes; throws when the connection is closed.
  func read(max: Int) throws -> [UInt8]
  func close()
}

#if canImport(Network)
/// Network.framework connection (TLS for rtmps://, system trust and host
/// name checks).
final class NetworkTransport: RtmpTransport {
  private var conn: NWConnection?
  private let queue = DispatchQueue(label: "loop.rtmp.net")

  func open(host: String, port: Int, tls: Bool, timeout: TimeInterval) throws {
    let tcp = NWProtocolTCP.Options()
    tcp.noDelay = true
    tcp.connectionTimeout = Int(timeout.rounded(.up))
    let params = NWParameters(tls: tls ? NWProtocolTLS.Options() : nil, tcp: tcp)
    guard let p = NWEndpoint.Port(rawValue: UInt16(port)) else { throw RtmpError.message("bad port \(port)") }
    let c = NWConnection(host: NWEndpoint.Host(host), port: p, using: params)
    let ready = DispatchSemaphore(value: 0)
    var failure: Error?
    c.stateUpdateHandler = { state in
      switch state {
      case .ready: ready.signal()
      case let .failed(e): failure = e; ready.signal()
      case let .waiting(e): failure = e; ready.signal()
      case .cancelled: ready.signal()
      default: break
      }
    }
    conn = c
    c.start(queue: queue)
    if ready.wait(timeout: .now() + timeout) == .timedOut {
      c.cancel()
      throw RtmpError.message("could not reach \(host)")
    }
    c.stateUpdateHandler = nil
    if let e = failure {
      c.cancel()
      throw RtmpError.message("could not reach \(host): \(e.localizedDescription)")
    }
  }

  func write(_ data: [UInt8]) throws {
    guard let c = conn else { throw RtmpError.message("connection closed") }
    let done = DispatchSemaphore(value: 0)
    var failure: NWError?
    c.send(content: Data(data), completion: .contentProcessed { e in
      failure = e
      done.signal()
    })
    done.wait()
    if let e = failure { throw RtmpError.message("send failed: \(e.localizedDescription)") }
  }

  func read(max: Int) throws -> [UInt8] {
    guard let c = conn else { throw RtmpError.message("connection closed") }
    let done = DispatchSemaphore(value: 0)
    var out: [UInt8] = []
    var failure: Error?
    var ended = false
    c.receive(minimumIncompleteLength: 1, maximumLength: max) { data, _, complete, e in
      if let d = data { out = [UInt8](d) }
      failure = e
      ended = complete && (data?.isEmpty ?? true)
      done.signal()
    }
    done.wait()
    if let e = failure { throw RtmpError.message("receive failed: \(e.localizedDescription)") }
    if out.isEmpty || ended { throw RtmpError.message("connection closed") }
    return out
  }

  func close() {
    conn?.cancel()
    conn = nil
  }
}

typealias DefaultTransport = NetworkTransport
#elseif canImport(Glibc)
/// Plain TCP for the Linux check (scripts/rtmp-check.sh); no TLS.
final class SocketTransport: RtmpTransport {
  private var fd: Int32 = -1

  func open(host: String, port: Int, tls: Bool, timeout: TimeInterval) throws {
    if tls { throw RtmpError.message("rtmps is not supported on Linux") }
    var hints = addrinfo()
    hints.ai_socktype = Int32(SOCK_STREAM.rawValue)
    var res: UnsafeMutablePointer<addrinfo>?
    guard getaddrinfo(host, String(port), &hints, &res) == 0, let ai = res else { throw RtmpError.message("could not resolve \(host)") }
    defer { freeaddrinfo(res) }
    fd = socket(ai.pointee.ai_family, ai.pointee.ai_socktype, ai.pointee.ai_protocol)
    guard fd >= 0, connect(fd, ai.pointee.ai_addr, ai.pointee.ai_addrlen) == 0 else { throw RtmpError.message("could not reach \(host)") }
    var one: Int32 = 1
    setsockopt(fd, Int32(IPPROTO_TCP), TCP_NODELAY, &one, socklen_t(MemoryLayout<Int32>.size))
  }

  func write(_ data: [UInt8]) throws {
    var p = 0
    while p < data.count {
      let n = data[p...].withUnsafeBytes { send(fd, $0.baseAddress, $0.count, Int32(MSG_NOSIGNAL)) }
      if n <= 0 { throw RtmpError.message("send failed") }
      p += n
    }
  }

  func read(max: Int) throws -> [UInt8] {
    var b = [UInt8](repeating: 0, count: max)
    let n = b.withUnsafeMutableBytes { recv(fd, $0.baseAddress, max, 0) }
    if n <= 0 { throw RtmpError.message("connection closed") }
    return Array(b[0..<n])
  }

  func close() {
    if fd >= 0 {
      shutdown(fd, Int32(SHUT_RDWR))
      Glibc.close(fd)
      fd = -1
    }
  }
}

typealias DefaultTransport = SocketTransport
#endif
