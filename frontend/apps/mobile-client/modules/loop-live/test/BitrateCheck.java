// Adaptive bitrate controller check (ADR 0048), run by scripts/rtmp-check.sh.
package expo.modules.looplive;
public class BitrateCheck {
  static void check(boolean ok, String what) { if (!ok) throw new AssertionError(what); }
  public static void main(String[] a) {
    Bitrate b = new Bitrate(2_500_000);
    check(b.tick(0, 0) == 0, "calm at max: no change");
    check(b.tick(3, 0) == 1_750_000, "drop cuts 30%");
    check(b.tick(3, 900_000) == 1_225_000, "queue cuts 30%");
    int n = 0; for (int i = 0; i < 20; i++) n = Math.max(n, b.tick(3, 900_000));
    check(b.current() == Bitrate.MIN_BPS, "floor " + b.current());
    for (int i = 0; i < 4; i++) check(b.tick(3, 0) == 0, "not yet calm");
    check(b.tick(3, 0) == 575_000, "five calm seconds raise 15%: " + b.current());
    for (int i = 0; i < 200; i++) b.tick(3, 0);
    check(b.current() == 2_500_000, "back to max " + b.current());
    System.out.println("Bitrate OK");
  }
}
