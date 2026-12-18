import AVFoundation

/// Microphone samples to AAC-LC packets (44.1 kHz mono), for
/// LivePipeline.swift. Muted sends silence, so the stream keeps its audio
/// track and timing.
final class AacEncoder {
  private let aac: AVAudioFormat
  private let bitRate: Int
  private var converter: AVAudioConverter?
  private var input: AVAudioFormat?
  private var startMs: Int64 = -1
  private var packets: Int64 = 0
  private let sampleRate: Int

  init?(sampleRate: Int, bitRate: Int) {
    var desc = AudioStreamBasicDescription(mSampleRate: Float64(sampleRate), mFormatID: kAudioFormatMPEG4AAC, mFormatFlags: 0,
                                           mBytesPerPacket: 0, mFramesPerPacket: 1024, mBytesPerFrame: 0, mChannelsPerFrame: 1,
                                           mBitsPerChannel: 0, mReserved: 0)
    guard let f = AVAudioFormat(streamDescription: &desc) else { return nil }
    aac = f
    self.bitRate = bitRate
    self.sampleRate = sampleRate
  }

  func encode(_ sample: CMSampleBuffer, silent: Bool, emit: ([UInt8], Int64) -> Void) {
    guard let fd = CMSampleBufferGetFormatDescription(sample),
          let asbd = CMAudioFormatDescriptionGetStreamBasicDescription(fd) else { return }
    if input == nil || input!.streamDescription.pointee.mSampleRate != asbd.pointee.mSampleRate
      || input!.streamDescription.pointee.mChannelsPerFrame != asbd.pointee.mChannelsPerFrame {
      guard let inFmt = AVAudioFormat(streamDescription: asbd), let c = AVAudioConverter(from: inFmt, to: aac) else { return }
      c.bitRate = bitRate
      input = inFmt
      converter = c
    }
    guard let inFmt = input, let c = converter else { return }
    let frames = AVAudioFrameCount(CMSampleBufferGetNumSamples(sample))
    guard frames > 0, let pcm = AVAudioPCMBuffer(pcmFormat: inFmt, frameCapacity: frames) else { return }
    pcm.frameLength = frames
    guard CMSampleBufferCopyPCMDataIntoAudioBufferList(sample, at: 0, frameCount: Int32(frames), into: pcm.mutableAudioBufferList) == noErr else { return }
    if silent {
      let abl = UnsafeMutableAudioBufferListPointer(pcm.mutableAudioBufferList)
      for b in abl { if let d = b.mData { memset(d, 0, Int(b.mDataByteSize)) } }
    }
    if startMs < 0 {
      startMs = Int64(CMTimeGetSeconds(CMSampleBufferGetPresentationTimeStamp(sample)) * 1000)
    }
    var fed = false
    while true {
      let out = AVAudioCompressedBuffer(format: aac, packetCapacity: 8, maximumPacketSize: max(c.maximumOutputPacketSize, 2048))
      var err: NSError?
      let status = c.convert(to: out, error: &err) { _, outStatus in
        if fed {
          outStatus.pointee = .noDataNow
          return nil
        }
        fed = true
        outStatus.pointee = .haveData
        return pcm
      }
      if status == .error { return }
      let n = Int(out.packetCount)
      if n > 0, let descs = out.packetDescriptions {
        let base = out.data.assumingMemoryBound(to: UInt8.self)
        for i in 0..<n {
          let d = descs[i]
          let bytes = Array(UnsafeBufferPointer(start: base + Int(d.mStartOffset), count: Int(d.mDataByteSize)))
          emit(bytes, startMs + packets * 1024 * 1000 / Int64(sampleRate))
          packets += 1
        }
      }
      if status != .haveData || n == 0 { return }
    }
  }
}
