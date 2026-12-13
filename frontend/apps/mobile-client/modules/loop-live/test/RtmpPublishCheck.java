import expo.modules.looplive.Flv;
import expo.modules.looplive.RtmpPublisher;
import java.nio.file.Files;
import java.nio.file.Paths;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicReference;

/**
 * JVM check of the phone's RTMP publisher (scripts/rtmp-check.sh): streams
 * an H.264 Annex-B file (with access unit delimiters) and an AAC ADTS file
 * to a real RTMP server, the way LivePipeline feeds MediaCodec output.
 * Usage: RtmpPublishCheck url key video.h264 audio.aac fps
 */
public final class RtmpPublishCheck {
  public static void main(String[] a) throws Exception {
    String url = a[0];
    String key = a[1];
    byte[] video = Files.readAllBytes(Paths.get(a[2]));
    byte[] audio = Files.readAllBytes(Paths.get(a[3]));
    int fps = Integer.parseInt(a[4]);

    // Access units: split at each delimiter.
    List<byte[]> nals = Flv.splitAnnexB(video, 0, video.length);
    List<List<byte[]>> units = new ArrayList<>();
    byte[] sps = null;
    byte[] pps = null;
    for (byte[] n : nals) {
      int t = Flv.nalType(n);
      if (t == Flv.NAL_SPS && sps == null) sps = n;
      if (t == Flv.NAL_PPS && pps == null) pps = n;
      if (t == Flv.NAL_AUD || units.isEmpty()) units.add(new ArrayList<>());
      units.get(units.size() - 1).add(n);
    }
    if (sps == null || pps == null) throw new IllegalStateException("no SPS/PPS");

    // ADTS frames.
    List<int[]> frames = new ArrayList<>();
    byte[] asc = null;
    for (int p = 0; p + 7 <= audio.length; ) {
      if ((audio[p] & 0xff) != 0xff || (audio[p + 1] & 0xf0) != 0xf0) throw new IllegalStateException("bad ADTS at " + p);
      boolean crc = (audio[p + 1] & 1) == 0;
      int len = ((audio[p + 3] & 3) << 11) | ((audio[p + 4] & 0xff) << 3) | ((audio[p + 5] & 0xe0) >>> 5);
      int head = crc ? 9 : 7;
      if (asc == null) {
        int profile = ((audio[p + 2] & 0xc0) >>> 6) + 1;
        int sr = (audio[p + 2] & 0x3c) >>> 2;
        int ch = ((audio[p + 2] & 1) << 2) | ((audio[p + 3] & 0xc0) >>> 6);
        int v = (profile << 11) | (sr << 7) | (ch << 3);
        asc = new byte[] {(byte) (v >>> 8), (byte) v};
      }
      frames.add(new int[] {p + head, len - head});
      p += len;
    }

    CountDownLatch up = new CountDownLatch(1);
    AtomicReference<String> failed = new AtomicReference<>();
    RtmpPublisher pub = new RtmpPublisher(url, key, new RtmpPublisher.Listener() {
      @Override
      public void onPublishing() {
        up.countDown();
      }

      @Override
      public void onFailed(String reason) {
        failed.set(reason);
        up.countDown();
      }

      @Override
      public void onNeedKeyframe() {}
    }, null, 10_000);
    pub.setMetadata(720, 1280, fps, 2500, 128, 44100, false);
    pub.sendVideoConfig(Flv.avcSequenceHeader(sps, pps));
    pub.sendAudioConfig(Flv.aacSequenceHeader(asc));
    pub.start();
    if (!up.await(15, TimeUnit.SECONDS)) throw new IllegalStateException("publish timed out");
    if (failed.get() != null) throw new IllegalStateException("publish failed: " + failed.get());

    // Real-time pacing, interleaved by timestamp.
    long t0 = System.nanoTime();
    int vi = 0;
    int ai = 0;
    while (vi < units.size() || ai < frames.size()) {
      long vts = vi < units.size() ? vi * 1000L / fps : Long.MAX_VALUE;
      long ats = ai < frames.size() ? ai * 1024L * 1000L / 44100 : Long.MAX_VALUE;
      long ts = Math.min(vts, ats);
      long wait = ts - (System.nanoTime() - t0) / 1_000_000;
      if (wait > 0) Thread.sleep(wait);
      if (vts <= ats) {
        List<byte[]> u = units.get(vi++);
        byte[] body = Flv.avcFrame(u, Flv.hasIdr(u));
        if (body != null) pub.sendVideo(body, 10_000 + vts, Flv.hasIdr(u));
      } else {
        int[] f = frames.get(ai++);
        pub.sendAudio(Flv.aacFrame(audio, f[0], f[1]), 10_000 + ats);
      }
      if (failed.get() != null) throw new IllegalStateException("stream failed: " + failed.get());
    }
    Thread.sleep(500);
    System.out.println("sent " + units.size() + " video and " + frames.size() + " audio frames, " + pub.bytesSent() + " bytes, dropped " + pub.framesDropped());
    pub.close();
  }
}
