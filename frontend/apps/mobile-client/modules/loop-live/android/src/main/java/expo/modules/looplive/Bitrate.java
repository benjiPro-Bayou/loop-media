package expo.modules.looplive;

/**
 * Adaptive bitrate (ADR 0048): once a second the pipeline reports how many
 * video frames the publisher has dropped so far and how many bytes wait in
 * its queue. A drop or a growing queue cuts the encoder bitrate by 30%;
 * five calm seconds in a row raise it by 15%, up to the starting rate.
 * Plain Java, so it is tested on the JVM.
 */
final class Bitrate {
  static final int MIN_BPS = 500_000;
  static final long CONGESTED_BYTES = 750_000;
  static final long CALM_BYTES = 150_000;
  static final int CALM_SECONDS = 5;

  private final int max;
  private int current;
  private int calm;
  private long lastDropped;

  Bitrate(int max) {
    this.max = max;
    this.current = max;
  }

  int current() {
    return current;
  }

  /** Returns the new bitrate when it should change, else 0. */
  int tick(long dropped, long queuedBytes) {
    boolean congested = dropped > lastDropped || queuedBytes > CONGESTED_BYTES;
    lastDropped = dropped;
    if (congested) {
      calm = 0;
      int next = Math.max(MIN_BPS, (int) (current * 0.7));
      if (next == current) return 0;
      current = next;
      return next;
    }
    if (queuedBytes > CALM_BYTES || current >= max) {
      calm = 0;
      return 0;
    }
    if (++calm < CALM_SECONDS) return 0;
    calm = 0;
    current = Math.min(max, (int) (current * 1.15));
    return current;
  }
}
