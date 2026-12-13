package expo.modules.looplive;

import java.io.ByteArrayOutputStream;
import java.util.ArrayList;
import java.util.List;

/**
 * FLV tag bodies for RTMP: H.264 in AVCC form and AAC (ADR 0020, phone
 * publishing). MediaCodec hands out H.264 in Annex-B form (start codes), so
 * frames are re-framed with 4-byte lengths and the parameter sets become an
 * AVCDecoderConfigurationRecord. Plain Java so it is unit tested on the JVM.
 */
public final class Flv {
  private Flv() {}

  public static final int NAL_IDR = 5;
  public static final int NAL_SPS = 7;
  public static final int NAL_PPS = 8;
  public static final int NAL_AUD = 9;

  /** Splits an Annex-B buffer into NAL units without their start codes. */
  public static List<byte[]> splitAnnexB(byte[] b, int off, int len) {
    List<byte[]> out = new ArrayList<>();
    int end = off + len;
    int start = -1;
    int i = off;
    while (i + 2 < end) {
      if (b[i] == 0 && b[i + 1] == 0 && (b[i + 2] == 1 || (i + 3 < end && b[i + 2] == 0 && b[i + 3] == 1))) {
        int sc = b[i + 2] == 1 ? 3 : 4;
        if (start >= 0) out.add(trimmed(b, start, i));
        start = i + sc;
        i += sc;
      } else {
        i++;
      }
    }
    if (start >= 0) {
      out.add(trimmed(b, start, end));
    } else if (len > 0) {
      out.add(copy(b, off, end)); // no start code: one bare NAL unit
    }
    out.removeIf(n -> n.length == 0);
    return out;
  }

  // A NAL unit never ends in a zero byte; zeros before the next start code
  // are padding (trailing_zero_8bits).
  private static byte[] trimmed(byte[] b, int from, int to) {
    while (to > from && b[to - 1] == 0) to--;
    return copy(b, from, to);
  }

  private static byte[] copy(byte[] b, int from, int to) {
    byte[] n = new byte[to - from];
    System.arraycopy(b, from, n, 0, n.length);
    return n;
  }

  public static int nalType(byte[] nal) {
    return nal.length == 0 ? -1 : nal[0] & 0x1f;
  }

  /** AVC sequence header tag body (keyframe, AVC, packet type 0). */
  public static byte[] avcSequenceHeader(byte[] sps, byte[] pps) {
    if (sps.length < 4) throw new IllegalArgumentException("SPS too short");
    ByteArrayOutputStream o = new ByteArrayOutputStream(16 + sps.length + pps.length);
    o.write(0x17);
    o.write(0);
    o.write(0);
    o.write(0);
    o.write(0);
    o.write(1); // configurationVersion
    o.write(sps[1]); // profile
    o.write(sps[2]); // compatibility
    o.write(sps[3]); // level
    o.write(0xff); // 4-byte NAL lengths
    o.write(0xe1); // one SPS
    o.write((sps.length >> 8) & 0xff);
    o.write(sps.length & 0xff);
    o.write(sps, 0, sps.length);
    o.write(1); // one PPS
    o.write((pps.length >> 8) & 0xff);
    o.write(pps.length & 0xff);
    o.write(pps, 0, pps.length);
    return o.toByteArray();
  }

  /**
   * AVC frame tag body from the NAL units of one access unit. Parameter sets
   * and access unit delimiters are left out (they travel in the sequence
   * header). Returns null when nothing remains.
   */
  public static byte[] avcFrame(List<byte[]> nals, boolean key) {
    int size = 5;
    for (byte[] n : nals) {
      int t = nalType(n);
      if (t != NAL_SPS && t != NAL_PPS && t != NAL_AUD) size += 4 + n.length;
    }
    if (size == 5) return null;
    byte[] o = new byte[size];
    o[0] = (byte) (key ? 0x17 : 0x27);
    o[1] = 1; // NALU; composition time 0 (no B-frames)
    int p = 5;
    for (byte[] n : nals) {
      int t = nalType(n);
      if (t == NAL_SPS || t == NAL_PPS || t == NAL_AUD) continue;
      o[p] = (byte) (n.length >>> 24);
      o[p + 1] = (byte) (n.length >>> 16);
      o[p + 2] = (byte) (n.length >>> 8);
      o[p + 3] = (byte) n.length;
      System.arraycopy(n, 0, o, p + 4, n.length);
      p += 4 + n.length;
    }
    return o;
  }

  /** True when the access unit holds an IDR slice. */
  public static boolean hasIdr(List<byte[]> nals) {
    for (byte[] n : nals) if (nalType(n) == NAL_IDR) return true;
    return false;
  }

  // 0xAF: AAC, 44 kHz, 16-bit, stereo. RTMP readers take the real layout
  // from the AudioSpecificConfig.
  public static byte[] aacSequenceHeader(byte[] asc) {
    byte[] o = new byte[2 + asc.length];
    o[0] = (byte) 0xaf;
    o[1] = 0;
    System.arraycopy(asc, 0, o, 2, asc.length);
    return o;
  }

  public static byte[] aacFrame(byte[] raw, int off, int len) {
    byte[] o = new byte[2 + len];
    o[0] = (byte) 0xaf;
    o[1] = 1;
    System.arraycopy(raw, off, o, 2, len);
    return o;
  }
}
