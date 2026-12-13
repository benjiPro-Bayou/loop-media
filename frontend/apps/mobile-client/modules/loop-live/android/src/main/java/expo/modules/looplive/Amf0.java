package expo.modules.looplive;

import java.io.ByteArrayOutputStream;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** The AMF0 subset RTMP commands use: numbers, booleans, strings, null, objects. */
final class Amf0 {
  private Amf0() {}

  static final class Writer {
    private final ByteArrayOutputStream o = new ByteArrayOutputStream(256);

    Writer number(double v) {
      o.write(0x00);
      long bits = Double.doubleToLongBits(v);
      for (int i = 7; i >= 0; i--) o.write((int) (bits >>> (i * 8)) & 0xff);
      return this;
    }

    Writer bool(boolean v) {
      o.write(0x01);
      o.write(v ? 1 : 0);
      return this;
    }

    Writer string(String s) {
      o.write(0x02);
      rawString(s);
      return this;
    }

    Writer nul() {
      o.write(0x05);
      return this;
    }

    Writer object(Map<String, Object> m) {
      o.write(0x03);
      props(m);
      return this;
    }

    /** ECMA array, as onMetaData uses. */
    Writer ecmaArray(Map<String, Object> m) {
      o.write(0x08);
      int n = m.size();
      o.write((n >>> 24) & 0xff);
      o.write((n >>> 16) & 0xff);
      o.write((n >>> 8) & 0xff);
      o.write(n & 0xff);
      props(m);
      return this;
    }

    private void props(Map<String, Object> m) {
      for (Map.Entry<String, Object> e : m.entrySet()) {
        rawString(e.getKey());
        value(e.getValue());
      }
      o.write(0);
      o.write(0);
      o.write(0x09);
    }

    @SuppressWarnings("unchecked")
    Writer value(Object v) {
      if (v == null) return nul();
      if (v instanceof Number) return number(((Number) v).doubleValue());
      if (v instanceof Boolean) return bool((Boolean) v);
      if (v instanceof Map) return object((Map<String, Object>) v);
      return string(v.toString());
    }

    private void rawString(String s) {
      byte[] b = s.getBytes(StandardCharsets.UTF_8);
      o.write((b.length >>> 8) & 0xff);
      o.write(b.length & 0xff);
      o.write(b, 0, b.length);
    }

    byte[] bytes() {
      return o.toByteArray();
    }
  }

  /** Decodes every value in a command body; unknown types end decoding. */
  static List<Object> decode(byte[] b) {
    List<Object> out = new ArrayList<>();
    int[] p = {0};
    try {
      while (p[0] < b.length) out.add(read(b, p));
    } catch (RuntimeException e) {
      // Keep what decoded: commands only need the leading values.
    }
    return out;
  }

  private static Object read(byte[] b, int[] p) {
    int t = b[p[0]++] & 0xff;
    switch (t) {
      case 0x00: {
        long bits = 0;
        for (int i = 0; i < 8; i++) bits = (bits << 8) | (b[p[0]++] & 0xff);
        return Double.longBitsToDouble(bits);
      }
      case 0x01:
        return b[p[0]++] != 0;
      case 0x02:
        return str(b, p);
      case 0x03:
        return obj(b, p);
      case 0x05:
      case 0x06:
        return null;
      case 0x08:
        p[0] += 4;
        return obj(b, p);
      case 0x0a: {
        int n = ((b[p[0]] & 0xff) << 24) | ((b[p[0] + 1] & 0xff) << 16) | ((b[p[0] + 2] & 0xff) << 8) | (b[p[0] + 3] & 0xff);
        p[0] += 4;
        List<Object> a = new ArrayList<>();
        for (int i = 0; i < n; i++) a.add(read(b, p));
        return a;
      }
      default:
        throw new IllegalStateException("AMF0 type " + t);
    }
  }

  private static String str(byte[] b, int[] p) {
    int n = ((b[p[0]] & 0xff) << 8) | (b[p[0] + 1] & 0xff);
    p[0] += 2;
    String s = new String(b, p[0], n, StandardCharsets.UTF_8);
    p[0] += n;
    return s;
  }

  private static Map<String, Object> obj(byte[] b, int[] p) {
    Map<String, Object> m = new LinkedHashMap<>();
    while (true) {
      String k = str(b, p);
      if (k.isEmpty() && (b[p[0]] & 0xff) == 0x09) {
        p[0]++;
        return m;
      }
      m.put(k, read(b, p));
    }
  }
}
