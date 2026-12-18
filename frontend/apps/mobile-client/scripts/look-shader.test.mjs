// Checks the live look shader (src/lib/lookShader.ts, ADR 0039) without a
// phone: it must compile with Skia (CanvasKit, the same SkSL compiler the
// app uses), take exactly the uniforms lookUniforms() builds, and do what
// the server's FFmpeg chain does on a few known pixels.
import assert from "node:assert/strict";
import { existsSync, mkdtempSync, readFileSync, writeFileSync, copyFileSync } from "node:fs";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { gunzipSync } from "node:zlib";
import { dirname, join } from "node:path";
import { test } from "node:test";
import { fileURLToPath, pathToFileURL } from "node:url";

const require = createRequire(import.meta.url);
const ts = require("typescript");
const lib = join(dirname(fileURLToPath(import.meta.url)), "../src/lib");
const out = mkdtempSync(join(tmpdir(), "look-"));
copyFileSync(join(lib, "looks.json"), join(out, "looks.json"));
for (const f of ["look", "lookShader"]) {
  const src = readFileSync(join(lib, `${f}.ts`), "utf8")
    .replace('from "./looks.json"', 'from "./looks.json" with { type: "json" }')
    .replace('from "./look"', 'from "./look.mjs"');
  writeFileSync(join(out, `${f}.mjs`), ts.transpileModule(src, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText);
}
const { EFFECTS, FILTERS, lookColour, SLIM_CENTRE, SLIM_GAIN, SLIM_RADIUS } = await import(pathToFileURL(join(out, "look.mjs")).href);
const { LOOK_SKSL, lookParams, lookUniforms } = await import(pathToFileURL(join(out, "lookShader.mjs")).href);
const ckDir = dirname(require.resolve("canvaskit-wasm/bin/full/canvaskit.js"));
const ck = await require("canvaskit-wasm/bin/full/canvaskit.js")({ locateFile: (f) => join(ckDir, f) });

let compileError = "";
const effect = ck.RuntimeEffect.Make(LOOK_SKSL, (e) => (compileError = e));

// Renders a W×H image of one flat colour (or a horizontal ramp) with a look.
function render(look, fill, W = 64, H = 96, faces = [], time = 1) {
  const base = ck.MakeSurface(W, H);
  const bc = base.getCanvas();
  const paint = new ck.Paint();
  if (fill === "ramp") paint.setShader(ck.Shader.MakeLinearGradient([0, 0], [W, 0], [ck.BLACK, ck.WHITE], null, ck.TileMode.Clamp));
  else paint.setColor(ck.Color(...fill, 1));
  bc.drawRect(ck.XYWHRect(0, 0, W, H), paint);
  const img = base.makeImageSnapshot();
  const surf = ck.MakeSurface(W, H);
  const p = new ck.Paint();
  p.setShader(effect.makeShaderWithChildren(lookUniforms(lookParams(look), W, H, 1, 0, time, undefined, faces), [img.makeShaderOptions(ck.TileMode.Clamp, ck.TileMode.Clamp, ck.FilterMode.Linear, ck.MipmapMode.None)]));
  surf.getCanvas().drawRect(ck.XYWHRect(0, 0, W, H), p);
  const px = surf.makeImageSnapshot().readPixels(0, 0, { width: W, height: H, colorType: ck.ColorType.RGBA_8888, alphaType: ck.AlphaType.Unpremul, colorSpace: ck.ColorSpace.SRGB });
  return (x, y) => [px[(y * W + x) * 4], px[(y * W + x) * 4 + 1], px[(y * W + x) * 4 + 2]];
}

test("the shader compiles and takes lookUniforms()", () => {
  assert.ok(effect, `SkSL did not compile: ${compileError}`);
  assert.equal(effect.getUniformFloatCount(), lookUniforms(lookParams({}), 10, 10, 1, 0, 0).length);
});

test("every filter matches the colour transform the server bakes", () => {
  for (const f of FILTERS) {
    const look = { filter: f.id };
    const a = lookColour(look);
    const at = render(look, [200, 120, 60])(10, 10);
    const want = [0, 1, 2].map((i) => Math.round(255 * Math.min(1, Math.max(0, a.o[i] + a.m[i * 3] * (200 / 255) + a.m[i * 3 + 1] * (120 / 255) + a.m[i * 3 + 2] * (60 / 255)))));
    at.forEach((v, i) => assert.ok(Math.abs(v - want[i]) <= 2, `${f.id}: got ${at}, want ${want}`));
  }
});

test("mono turns colour grey and beauty brightens", () => {
  const [r, g, b] = render({ filter: "mono" }, [255, 0, 0])(5, 5);
  assert.ok(r === g && g === b && Math.abs(r - 54) <= 2, `mono red = ${[r, g, b]}`);
  const dark = render({}, [40, 40, 40])(5, 5)[0];
  const lifted = render({ brighten: 1 }, [40, 40, 40])(5, 5)[0];
  assert.ok(lifted > dark + 25, `brighten ${dark} -> ${lifted}`);
});

test("effects change the picture", () => {
  const vig = render({ effect: "vignette" }, [200, 200, 200]);
  assert.ok(vig(0, 0)[0] < vig(32, 48)[0] - 60, "vignette darkens corners");
  const mir = render({ effect: "mirror" }, "ramp");
  assert.ok(Math.abs(mir(5, 10)[0] - mir(58, 10)[0]) <= 3, "mirror reflects the left half");
  for (const e of EFFECTS) assert.ok(lookParams({ effect: e.id }).effect > 0, `${e.id} has a shader branch`);
});

test("face slimming matches the server's warp", () => {
  const face = [32, 40, 36, 0, 1];
  const plain = render({}, "ramp");
  const slim = render({ slim: 1 }, "ramp", 64, 96, face);
  // Away from the face nothing changes.
  assert.deepEqual(slim(2, 90), plain(2, 90));
  // backend/internal/media/face/slim.go Offset(), for a jaw pixel.
  const [x, y] = [22, 50];
  const ax = -face[4], ay = face[3];
  const across = (x + 0.5 - face[0]) * ax + (y + 0.5 - face[1]) * ay;
  const u = across / face[2], v = ((x + 0.5 - face[0]) * face[3] + (y + 0.5 - face[1]) * face[4]) / face[2];
  const e = (u / SLIM_RADIUS) ** 2 + ((v - SLIM_CENTRE) / SLIM_RADIUS) ** 2;
  const t = Math.min(1, Math.max(0, (v + 0.25) / 0.55));
  const w = (1 - e) ** 2 * t * t * (3 - 2 * t) * SLIM_GAIN;
  const sx = x + 0.5 + ax * across * w;
  assert.ok(e < 1 && sx < x, "test pixel is inside the slimmed jaw");
  const want = (sx / 64) * 255;
  assert.ok(Math.abs(slim(x, y)[0] - want) <= 4, `slimmed jaw ${slim(x, y)[0]}, server warp ${want.toFixed(1)}`);
  assert.ok(slim(x, y)[0] < plain(x, y)[0] - 3, "jaw samples from further out");
});

// Animated effects and AR masks (ADR 0050): the media worker draws them in
// Go (backend/internal/media/decorate.go), which keeps what it drew in
// testdata/decor.json; the shader must draw the same.
const decorFixture = join(dirname(fileURLToPath(import.meta.url)), "../../../../backend/internal/media/testdata/decor.json");
test("animated effects and masks match the server's drawing", { skip: !existsSync(decorFixture) && "backend fixture not found" }, () => {
  const fx = JSON.parse(readFileSync(decorFixture, "utf8"));
  for (const c of fx.cases) {
    const want = gunzipSync(Buffer.from(c.rgb, "base64"));
    const at = render(c.look, [128, 128, 128], fx.w, fx.h, fx.face, c.t);
    let sum = 0;
    let off = 0;
    let drawn = 0;
    for (let y = 0; y < fx.h; y++) {
      for (let x = 0; x < fx.w; x++) {
        const got = at(x, y);
        const o = (y * fx.w + x) * 3;
        let worst = 0;
        for (let i = 0; i < 3; i++) {
          const d = Math.abs(got[i] - want[o + i]);
          sum += d;
          worst = Math.max(worst, d);
        }
        if (worst > 24) off++;
        if (want[o] !== 128 || want[o + 1] !== 128 || want[o + 2] !== 128) drawn++;
      }
    }
    const n = fx.w * fx.h;
    assert.ok(drawn > 0, `${c.name}: the server drew nothing`);
    assert.ok(sum / (n * 3) < 0.6, `${c.name}: mean difference ${(sum / (n * 3)).toFixed(2)}`);
    assert.ok(off <= Math.max(3, drawn * 0.03), `${c.name}: ${off} of ${drawn} drawn pixels differ`);
  }
});
