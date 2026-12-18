package expo.modules.looplive;

import java.io.BufferedInputStream;
import java.io.BufferedOutputStream;
import java.io.EOFException;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.net.URI;
import java.security.SecureRandom;
import java.util.ArrayDeque;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.BlockingQueue;
import java.util.concurrent.LinkedBlockingQueue;
import java.util.concurrent.TimeUnit;
import javax.net.ssl.HostnameVerifier;
import javax.net.ssl.SSLParameters;
import javax.net.ssl.SSLSocket;
import javax.net.ssl.SSLSocketFactory;

/**
 * A small RTMP(S) publisher (ADR 0020, phone publishing): handshake,
 * connect, createStream, publish, then FLV audio and video messages. It
 * speaks to OvenMediaEngine the way OBS does. One thread connects and then
 * writes; another reads server messages (acknowledgements, pings, status).
 * When the network can't keep up, video frames are dropped up to the next
 * keyframe instead of letting the delay grow. Plain Java (no Android APIs)
 * so it is tested on the JVM against a real RTMP server.
 */
public final class RtmpPublisher {
  public interface Listener {
    /** The server accepted the stream; media now flows. */
    void onPublishing();

    /** The stream can't go on: connect, publish or the connection failed. */
    void onFailed(String reason);

    /** Video was dropped to catch up; the encoder should send a keyframe. */
    void onNeedKeyframe();
  }

  private static final int CHUNK_OUT = 4096;
  private static final int CS_CONTROL = 2;
  private static final int CS_COMMAND = 3;
  private static final int CS_AUDIO = 4;
  private static final int CS_VIDEO = 6;
  private static final long SOFT_QUEUE = 1_500_000; // drop delta frames above this
  private static final long HARD_QUEUE = 6_000_000; // drop all video above this

  private final URI uri;
  private final String app;
  private final String key;
  private final Listener listener;
  private final HostnameVerifier verifier;
  private final int timeoutMs;

  private final Object lock = new Object();
  private final ArrayDeque<Msg> queue = new ArrayDeque<>();
  private long queued;
  private boolean publishing;
  private boolean closed;
  private boolean ending;
  private boolean waitKey = true;
  private long base = -1;
  private byte[] videoConfig;
  private byte[] audioConfig;
  private Map<String, Object> metadata;

  private final BlockingQueue<List<Object>> commands = new LinkedBlockingQueue<>();
  private Socket socket;
  private volatile long bytesSent;
  private volatile long dropped;
  private Thread writer;

  private static final class Msg {
    final int type;
    final int cs;
    final int ts;
    final byte[] body;
    final boolean video;
    final boolean key;

    Msg(int type, int cs, int ts, byte[] body, boolean video, boolean key) {
      this.type = type;
      this.cs = cs;
      this.ts = ts;
      this.body = body;
      this.video = video;
      this.key = key;
    }
  }

  /**
   * @param url the ingest server, rtmp://host[:port]/app or rtmps://…
   * @param key the stream key (the stream name to publish)
   * @param verifier checks the TLS host name; null uses the JVM's check
   */
  public RtmpPublisher(String url, String key, Listener listener, HostnameVerifier verifier, int timeoutMs) {
    this.uri = URI.create(url);
    String scheme = uri.getScheme();
    if (!"rtmp".equals(scheme) && !"rtmps".equals(scheme)) throw new IllegalArgumentException("not an RTMP URL");
    String path = uri.getPath() == null ? "" : uri.getPath().replaceAll("^/+|/+$", "");
    if (path.isEmpty() || uri.getHost() == null) throw new IllegalArgumentException("RTMP URL needs a host and an application");
    this.app = path;
    this.key = key;
    this.listener = listener;
    this.verifier = verifier;
    this.timeoutMs = timeoutMs;
  }

  public void start() {
    writer = new Thread(this::run, "loop-rtmp");
    writer.start();
  }

  public long bytesSent() {
    return bytesSent;
  }

  public long framesDropped() {
    return dropped;
  }

  /** Bytes waiting to be sent (adaptive bitrate, ADR 0048). */
  public long queuedBytes() {
    synchronized (lock) {
      return queued;
    }
  }

  public boolean isPublishing() {
    synchronized (lock) {
      return publishing && !closed;
    }
  }

  /** Stream description sent as @setDataFrame onMetaData once publishing. */
  public void setMetadata(int width, int height, int fps, int videoKbps, int audioKbps, int sampleRate, boolean stereo) {
    Map<String, Object> m = new LinkedHashMap<>();
    m.put("width", width);
    m.put("height", height);
    m.put("framerate", fps);
    m.put("videocodecid", 7);
    m.put("videodatarate", videoKbps);
    m.put("audiocodecid", 10);
    m.put("audiodatarate", audioKbps);
    m.put("audiosamplerate", sampleRate);
    m.put("audiosamplesize", 16);
    m.put("stereo", stereo);
    m.put("encoder", "Loop phone");
    synchronized (lock) {
      metadata = m;
    }
  }

  public void sendVideoConfig(byte[] body) {
    synchronized (lock) {
      videoConfig = body;
      if (publishing) enqueue(new Msg(9, CS_VIDEO, stamp(-1), body, false, true));
    }
  }

  public void sendAudioConfig(byte[] body) {
    synchronized (lock) {
      audioConfig = body;
      if (publishing) enqueue(new Msg(8, CS_AUDIO, stamp(-1), body, false, false));
    }
  }

  /** One video tag body at tsMs (any monotonic clock in ms, shared with audio). */
  public void sendVideo(byte[] body, long tsMs, boolean key) {
    boolean ask = false;
    synchronized (lock) {
      if (!publishing || closed || ending) return;
      if (waitKey && !key) {
        dropped++;
        return;
      }
      if (queued > HARD_QUEUE || (!key && queued > SOFT_QUEUE)) {
        // Too far behind: drop queued delta frames and wait for a keyframe.
        int before = queue.size();
        queue.removeIf(m -> {
          if (m.video && !m.key) {
            queued -= m.body.length;
            return true;
          }
          return false;
        });
        dropped += before - queue.size() + 1;
        if (!key) {
          ask = !waitKey;
          waitKey = true;
        }
      }
      if (!ask && (key || !waitKey)) {
        waitKey = false;
        enqueue(new Msg(9, CS_VIDEO, stamp(tsMs), body, true, key));
      }
    }
    if (ask) listener.onNeedKeyframe();
  }

  public void sendAudio(byte[] body, long tsMs) {
    synchronized (lock) {
      if (!publishing || closed || ending || waitKey) return;
      enqueue(new Msg(8, CS_AUDIO, stamp(tsMs), body, false, false));
    }
  }

  /**
   * Ends the stream: tells the server the stream is over (so it ends the
   * LIVE at once), then closes. Safe to call more than once.
   */
  public void close() {
    Thread w;
    synchronized (lock) {
      if (closed || ending) return;
      if (!publishing) {
        closed = true;
        lock.notifyAll();
      } else {
        ending = true;
        queue.clear();
        queued = 0;
        enqueue(new Msg(20, CS_COMMAND, 0, new Amf0.Writer().string("FCUnpublish").number(6).nul().string(key).bytes(), false, false));
        enqueue(new Msg(20, CS_COMMAND, 0, new Amf0.Writer().string("deleteStream").number(7).nul().number(streamId).bytes(), false, false));
      }
      w = writer;
    }
    if (w != null && w != Thread.currentThread()) {
      try {
        w.join(1500);
      } catch (InterruptedException e) {
        Thread.currentThread().interrupt();
      }
    }
    shut();
  }

  private void shut() {
    Socket s;
    synchronized (lock) {
      closed = true;
      queue.clear();
      lock.notifyAll();
      s = socket;
    }
    if (s != null) {
      try {
        s.close();
      } catch (IOException ignored) {
        // closing anyway
      }
    }
  }

  // Timestamps start at 0 with the first frame sent after publishing.
  private int stamp(long tsMs) {
    if (tsMs < 0) return 0; // sequence headers
    if (base < 0) base = tsMs;
    return (int) Math.max(0, tsMs - base);
  }

  private void enqueue(Msg m) {
    queue.add(m);
    queued += m.body.length;
    lock.notifyAll();
  }

  private void run() {
    try {
      Socket s = open();
      synchronized (lock) {
        if (closed) {
          s.close();
          return;
        }
        socket = s;
      }
      OutputStream out = new BufferedOutputStream(s.getOutputStream(), 64 * 1024);
      InputStream in = new BufferedInputStream(s.getInputStream(), 16 * 1024);
      handshake(in, out);
      Reader reader = new Reader(in);
      Thread rt = new Thread(reader, "loop-rtmp-read");
      rt.setDaemon(true);
      rt.start();
      negotiate(out);
      pump(out);
    } catch (Exception e) {
      boolean wasClosed;
      synchronized (lock) {
        wasClosed = closed || ending;
        closed = true;
        lock.notifyAll();
      }
      if (!wasClosed) listener.onFailed(e.getMessage() == null ? e.getClass().getSimpleName() : e.getMessage());
    } finally {
      shut();
    }
  }

  private Socket open() throws IOException {
    boolean tls = "rtmps".equals(uri.getScheme());
    int port = uri.getPort() > 0 ? uri.getPort() : (tls ? 443 : 1935);
    Socket raw = new Socket();
    raw.setTcpNoDelay(true);
    raw.connect(new InetSocketAddress(uri.getHost(), port), timeoutMs);
    raw.setSoTimeout(0);
    if (!tls) return raw;
    SSLSocket s = (SSLSocket) ((SSLSocketFactory) SSLSocketFactory.getDefault()).createSocket(raw, uri.getHost(), port, true);
    SSLParameters p = s.getSSLParameters();
    p.setEndpointIdentificationAlgorithm("HTTPS");
    s.setSSLParameters(p);
    s.setSoTimeout(timeoutMs);
    s.startHandshake();
    s.setSoTimeout(0);
    if (verifier != null && !verifier.verify(uri.getHost(), s.getSession())) {
      s.close();
      throw new IOException("TLS certificate does not match " + uri.getHost());
    }
    return s;
  }

  // Simple handshake: C0+C1, read S0+S1+S2, echo S1 as C2.
  private void handshake(InputStream in, OutputStream out) throws IOException {
    byte[] c1 = new byte[1536];
    new SecureRandom().nextBytes(c1);
    for (int i = 0; i < 8; i++) c1[i] = 0;
    out.write(3);
    out.write(c1);
    out.flush();
    int v = in.read();
    if (v < 0) throw new EOFException("server closed during handshake");
    if (v != 3) throw new IOException("RTMP version " + v + " not supported");
    byte[] s1 = readFully(in, 1536);
    readFully(in, 1536); // S2
    out.write(s1);
    out.flush();
    bytesSent += 1 + 1536 * 2;
  }

  private void negotiate(OutputStream out) throws IOException, InterruptedException {
    byte[] size = {0, 0, (byte) (CHUNK_OUT >> 8), (byte) (CHUNK_OUT & 0xff)};
    write(out, new Msg(1, CS_CONTROL, 0, size, false, false), 0);
    String tcUrl = uri.getScheme() + "://" + uri.getHost() + (uri.getPort() > 0 ? ":" + uri.getPort() : "") + "/" + app;
    Map<String, Object> props = new LinkedHashMap<>();
    props.put("app", app);
    props.put("type", "nonprivate");
    props.put("flashVer", "FMLE/3.0 (compatible; Loop)");
    props.put("tcUrl", tcUrl);
    command(out, 0, new Amf0.Writer().string("connect").number(1).object(props).bytes());
    out.flush();
    expectResult(1, "connect");
    command(out, 0, new Amf0.Writer().string("releaseStream").number(2).nul().string(key).bytes());
    command(out, 0, new Amf0.Writer().string("FCPublish").number(3).nul().string(key).bytes());
    command(out, 0, new Amf0.Writer().string("createStream").number(4).nul().bytes());
    out.flush();
    List<Object> created = expectResult(4, "createStream");
    int sid = created.size() > 3 && created.get(3) instanceof Double ? ((Double) created.get(3)).intValue() : 1;
    streamId = sid;
    command(out, sid, new Amf0.Writer().string("publish").number(5).nul().string(key).string("live").bytes());
    out.flush();
    long deadline = System.currentTimeMillis() + timeoutMs;
    while (true) {
      List<Object> c = nextCommand(deadline, "publish");
      if (c.isEmpty()) continue;
      if ("onStatus".equals(c.get(0))) {
        Map<?, ?> info = c.size() > 3 && c.get(3) instanceof Map ? (Map<?, ?>) c.get(3) : null;
        String code = info == null ? "" : String.valueOf(info.get("code"));
        if ("NetStream.Publish.Start".equals(code)) break;
        if (info != null && "error".equals(info.get("level"))) throw new IOException("server refused the stream (" + code + ")");
      } else if ("_error".equals(c.get(0))) {
        throw new IOException("server refused the stream");
      }
    }
    synchronized (lock) {
      if (closed) return;
      publishing = true;
      if (metadata != null) {
        byte[] meta = new Amf0.Writer().string("@setDataFrame").string("onMetaData").ecmaArray(metadata).bytes();
        enqueue(new Msg(18, CS_AUDIO, 0, meta, false, false));
      }
      if (videoConfig != null) enqueue(new Msg(9, CS_VIDEO, 0, videoConfig, false, true));
      if (audioConfig != null) enqueue(new Msg(8, CS_AUDIO, 0, audioConfig, false, false));
    }
    listener.onPublishing();
    listener.onNeedKeyframe();
  }

  private int streamId = 1;

  private List<Object> expectResult(int tid, String what) throws IOException, InterruptedException {
    long deadline = System.currentTimeMillis() + timeoutMs;
    while (true) {
      List<Object> c = nextCommand(deadline, what);
      if (c.size() < 2 || !(c.get(1) instanceof Double) || ((Double) c.get(1)).intValue() != tid) continue;
      if ("_result".equals(c.get(0))) return c;
      if ("_error".equals(c.get(0))) {
        Object info = c.size() > 3 ? c.get(3) : null;
        String desc = info instanceof Map ? String.valueOf(((Map<?, ?>) info).get("description")) : what;
        throw new IOException("server refused " + what + ": " + desc);
      }
    }
  }

  private List<Object> nextCommand(long deadline, String what) throws IOException, InterruptedException {
    long wait = deadline - System.currentTimeMillis();
    List<Object> c = wait > 0 ? commands.poll(wait, TimeUnit.MILLISECONDS) : null;
    if (c == null) {
      synchronized (lock) {
        if (closed) throw new IOException("connection closed");
      }
      throw new IOException("no answer to " + what);
    }
    if (c == CLOSED) throw new IOException("server closed the connection");
    return c;
  }

  private static final List<Object> CLOSED = new java.util.ArrayList<>();

  private void command(OutputStream out, int sid, byte[] body) throws IOException {
    write(out, new Msg(20, CS_COMMAND, 0, body, false, false), sid);
  }

  private void pump(OutputStream out) throws IOException, InterruptedException {
    while (true) {
      Msg m;
      synchronized (lock) {
        while (queue.isEmpty() && !closed && !ending) lock.wait(500);
        if (closed) return;
        if (queue.isEmpty()) {
          out.flush();
          return; // ending: the goodbye commands are out
        }
        m = queue.poll();
        queued -= m.body.length;
      }
      write(out, m, m.type <= 6 ? 0 : streamId); // protocol control goes on stream 0
      boolean more;
      synchronized (lock) {
        more = !queue.isEmpty();
      }
      if (!more) out.flush();
    }
  }

  // Each message: a type-0 header, then type-3 headers between chunks.
  private void write(OutputStream out, Msg m, int sid) throws IOException {
    boolean ext = m.ts >= 0xffffff;
    int ts = ext ? 0xffffff : m.ts;
    byte[] h = new byte[12 + (ext ? 4 : 0)];
    h[0] = (byte) (m.cs & 0x3f);
    h[1] = (byte) (ts >>> 16);
    h[2] = (byte) (ts >>> 8);
    h[3] = (byte) ts;
    h[4] = (byte) (m.body.length >>> 16);
    h[5] = (byte) (m.body.length >>> 8);
    h[6] = (byte) m.body.length;
    h[7] = (byte) m.type;
    h[8] = (byte) sid;
    h[9] = (byte) (sid >>> 8);
    h[10] = (byte) (sid >>> 16);
    h[11] = (byte) (sid >>> 24);
    if (ext) putInt(h, 12, m.ts);
    out.write(h);
    long n = h.length;
    int p = 0;
    while (p < m.body.length) {
      if (p > 0) {
        out.write(0xc0 | (m.cs & 0x3f));
        n++;
        if (ext) {
          byte[] e = new byte[4];
          putInt(e, 0, m.ts);
          out.write(e);
          n += 4;
        }
      }
      int len = Math.min(CHUNK_OUT, m.body.length - p);
      out.write(m.body, p, len);
      p += len;
      n += len;
    }
    bytesSent += n;
  }

  private static void putInt(byte[] b, int o, int v) {
    b[o] = (byte) (v >>> 24);
    b[o + 1] = (byte) (v >>> 16);
    b[o + 2] = (byte) (v >>> 8);
    b[o + 3] = (byte) v;
  }

  private static byte[] readFully(InputStream in, int n) throws IOException {
    byte[] b = new byte[n];
    int p = 0;
    while (p < n) {
      int r = in.read(b, p, n - p);
      if (r < 0) throw new EOFException("connection closed");
      p += r;
    }
    return b;
  }

  /** Reads server messages: control, pings and commands. */
  private final class Reader implements Runnable {
    private final InputStream in;
    private int chunkIn = 128;
    private long windowIn = 2_500_000;
    private long received;
    private long acked;
    private final Map<Integer, Chunk> chunks = new HashMap<>();

    Reader(InputStream in) {
      this.in = in;
    }

    private final class Chunk {
      int ts;
      int delta;
      int len;
      int type;
      boolean ext;
      byte[] buf;
      int have;
    }

    @Override
    public void run() {
      try {
        while (true) readChunk();
      } catch (IOException e) {
        commands.add(CLOSED);
        boolean wasClosed;
        synchronized (lock) {
          wasClosed = closed || ending;
          closed = true;
          lock.notifyAll();
        }
        if (!wasClosed) listener.onFailed("connection lost");
      }
    }

    private int u8() throws IOException {
      int v = in.read();
      if (v < 0) throw new EOFException();
      received++;
      return v;
    }

    private int un(int n) throws IOException {
      int v = 0;
      for (int i = 0; i < n; i++) v = (v << 8) | u8();
      return v;
    }

    private void readChunk() throws IOException {
      int b0 = u8();
      int fmt = b0 >>> 6;
      int cs = b0 & 0x3f;
      if (cs == 0) cs = 64 + u8();
      else if (cs == 1) cs = 64 + u8() + u8() * 256;
      Chunk c = chunks.get(cs);
      if (c == null) {
        c = new Chunk();
        chunks.put(cs, c);
      }
      boolean starting = c.buf == null;
      if (fmt <= 2) {
        int t = un(3);
        if (fmt <= 1) {
          c.len = un(3);
          c.type = u8();
        }
        if (fmt == 0) {
          u8();
          u8();
          u8();
          u8(); // message stream id, little endian
        }
        c.ext = t == 0xffffff;
        if (c.ext) t = un(4);
        if (fmt == 0) {
          c.ts = t;
          c.delta = 0;
        } else {
          c.delta = t;
          c.ts += t;
        }
      } else {
        if (c.ext) un(4);
        if (starting) c.ts += c.delta;
      }
      if (c.buf == null) {
        c.buf = new byte[c.len];
        c.have = 0;
      }
      int n = Math.min(chunkIn, c.len - c.have);
      int p = 0;
      while (p < n) {
        int r = in.read(c.buf, c.have + p, n - p);
        if (r < 0) throw new EOFException();
        p += r;
      }
      received += n;
      c.have += n;
      if (c.have >= c.len) {
        byte[] body = c.buf;
        c.buf = null;
        handle(c.type, body);
      }
      if (received - acked >= windowIn) {
        acked = received;
        sendControl(3, (int) received);
      }
    }

    private void handle(int type, byte[] body) throws IOException {
      switch (type) {
        case 1:
          if (body.length >= 4) chunkIn = ((body[0] & 0x7f) << 24) | ((body[1] & 0xff) << 16) | ((body[2] & 0xff) << 8) | (body[3] & 0xff);
          break;
        case 5:
          if (body.length >= 4) windowIn = ((long) (body[0] & 0xff) << 24) | ((body[1] & 0xff) << 16) | ((body[2] & 0xff) << 8) | (body[3] & 0xff);
          break;
        case 6:
          if (body.length >= 4) sendControl(5, ((body[0] & 0xff) << 24) | ((body[1] & 0xff) << 16) | ((body[2] & 0xff) << 8) | (body[3] & 0xff));
          break;
        case 4:
          if (body.length >= 6 && body[0] == 0 && body[1] == 6) {
            byte[] pong = new byte[6];
            pong[1] = 7;
            System.arraycopy(body, 2, pong, 2, 4);
            writeRaw(new Msg(4, CS_CONTROL, 0, pong, false, false));
          }
          break;
        case 20:
          commands.add(Amf0.decode(body));
          break;
        case 17:
          if (body.length > 1) {
            byte[] b = new byte[body.length - 1];
            System.arraycopy(body, 1, b, 0, b.length);
            commands.add(Amf0.decode(b));
          }
          break;
        default:
          break;
      }
    }

    private void sendControl(int type, int value) {
      byte[] b = new byte[4];
      putInt(b, 0, value);
      writeRaw(new Msg(type, CS_CONTROL, 0, b, false, false));
    }

    // Control replies go through the media queue so writes never interleave.
    private void writeRaw(Msg m) {
      synchronized (lock) {
        if (closed) return;
        queue.addFirst(m);
        queued += m.body.length;
        lock.notifyAll();
      }
    }
  }
}
