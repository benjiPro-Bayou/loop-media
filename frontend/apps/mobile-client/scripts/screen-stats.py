"""Reads `adb exec-out screencap` raw output (no -p), or with --rgba W H a
raw RGBA frame (a LIVE stream frame from FFmpeg), and prints JSON stats of
the centre of the picture: mean RGB, mean colourfulness (|r-g|+|g-b|) and
luma spread. Used by emulator-smoke.sh to check camera looks."""
import json
import struct
import sys

if sys.argv[1] == "--rgba":
    w, h = int(sys.argv[2]), int(sys.argv[3])
    px = memoryview(open(sys.argv[4], "rb").read())
else:
    data = open(sys.argv[1], "rb").read()
    w, h, fmt = struct.unpack_from("<III", data, 0)
    # Android 10+ adds a 4-byte colour space after the format.
    off = 16 if len(data) >= 16 + w * h * 4 else 12
    px = memoryview(data)[off:]
x0, x1, y0, y1 = w // 4, 3 * w // 4, h // 3, 2 * h // 3
n = 0
sr = sg = sb = sc = 0
lumas = []
for y in range(y0, y1, 4):
    row = (y * w) * 4
    for x in range(x0, x1, 4):
        i = row + x * 4
        r, g, b = px[i], px[i + 1], px[i + 2]
        sr += r; sg += g; sb += b
        sc += abs(r - g) + abs(g - b)
        lumas.append((299 * r + 587 * g + 114 * b) // 1000)
        n += 1
mean = sum(lumas) / n
spread = (sum((l - mean) ** 2 for l in lumas) / n) ** 0.5
print(json.dumps({"w": w, "h": h, "r": sr / n, "g": sg / n, "b": sb / n, "colour": sc / n, "spread": spread}))
