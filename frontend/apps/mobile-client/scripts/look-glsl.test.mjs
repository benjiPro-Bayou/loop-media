// Checks the GLSL look shader the phone's LIVE encoder runs (LOOK_GLSL in
// src/lib/lookShader.ts, modules/loop-live, ADR 0020 phase 2). It must
// compile as GLSL ES 1.0 (WebGL 1 in Chromium, the language of Android's
// GLES 2) and draw every look like the SkSL preview shader does
// (CanvasKit), so viewers see what the creator saw.
// Set LOOP_CHROMIUM_PATH to use a Chromium other than Playwright's own.
import assert from "node:assert/strict";
import { copyFileSync, mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { after, before, test } from "node:test";
import { fileURLToPath, pathToFileURL } from "node:url";

const require = createRequire(import.meta.url);
const ts = require("typescript");
const lib = join(dirname(fileURLToPath(import.meta.url)), "../src/lib");
const out = mkdtempSync(join(tmpdir(), "look-glsl-"));
copyFileSync(join(lib, "looks.json"), join(out, "looks.json"));
for (const f of ["look", "lookShader"]) {
  const src = readFileSync(join(lib, `${f}.ts`), "utf8")
    .replace('from "./looks.json"', 'from "./looks.json" with { type: "json" }')
    .replace('from "./look"', 'from "./look.mjs"');
  writeFileSync(join(out, `${f}.mjs`), ts.transpileModule(src, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText);
}
const { EFFECTS, FILTERS, MASKS } = await import(pathToFileURL(join(out, "look.mjs")).href);
const { LOOK_GLSL, LOOK_GLSL_PLAIN, LOOK_SKSL, LOOK_UNIFORMS, liveLook, lookParams, lookUniforms } = await import(pathToFileURL(join(out, "lookShader.mjs")).href);
const ckDir = dirname(require.resolve("canvaskit-wasm/bin/full/canvaskit.js"));
const ck = await require("canvaskit-wasm/bin/full/canvaskit.js")({ locateFile: (f) => join(ckDir, f) });
const skEffect = ck.RuntimeEffect.Make(LOOK_SKSL);

const W = 72;
const H = 128;
// A busy test picture: colour ramps, a checker and a bright disc.
const picture = new Uint8Array(W * H * 4);
for (let y = 0; y < H; y++) {
  for (let x = 0; x < W; x++) {
    const i = (y * W + x) * 4;
    const disc = Math.hypot(x - 40, y - 50) < 18;
    picture[i] = disc ? 250 : Math.round((x / (W - 1)) * 255);
    picture[i + 1] = disc ? 210 : Math.round((y / (H - 1)) * 255);
    picture[i + 2] = ((x >> 3) + (y >> 3)) % 2 ? 200 : 40;
    picture[i + 3] = 255;
  }
}

function skia(look, faces) {
  const img = ck.MakeImage({ width: W, height: H, alphaType: ck.AlphaType.Unpremul, colorType: ck.ColorType.RGBA_8888, colorSpace: ck.ColorSpace.SRGB }, picture, W * 4);
  const surf = ck.MakeSurface(W, H);
  const p = new ck.Paint();
  p.setShader(skEffect.makeShaderWithChildren(lookUniforms(lookParams(look), W, H, 1, 0, 0, undefined, faces), [img.makeShaderOptions(ck.TileMode.Clamp, ck.TileMode.Clamp, ck.FilterMode.Linear, ck.MipmapMode.None)]));
  surf.getCanvas().drawRect(ck.XYWHRect(0, 0, W, H), p);
  return surf.makeImageSnapshot().readPixels(0, 0, { width: W, height: H, colorType: ck.ColorType.RGBA_8888, alphaType: ck.AlphaType.Unpremul, colorSpace: ck.ColorSpace.SRGB });
}

let browser;
let page;
before(async () => {
  const { chromium } = require("@playwright/test");
  browser = await chromium.launch({ executablePath: process.env.LOOP_CHROMIUM_PATH || undefined, args: ["--use-angle=swiftshader", "--enable-unsafe-swiftshader"] });
  page = await browser.newPage();
  await page.setContent(`<canvas id="c" width="${W}" height="${H}"></canvas>`);
});
after(async () => browser?.close());

// Draws the picture through the GLSL shader the way LivePipeline does:
// texture uploaded top row last (t = 1 is the top), uniforms by name,
// faces set like setLookUniforms(), pixels read back top row first.
async function gl(look, faces = []) {
  const l = liveLook(look);
  const values = lookUniforms(lookParams(look), W, H, 1, 0, 0, undefined, faces);
  return page.evaluate(
    ({ glsl, names, sizes, values, pic, W, H }) => {
      const c = document.getElementById("c");
      const g = c.getContext("webgl", { preserveDrawingBuffer: true, premultipliedAlpha: false });
      const sh = (type, src) => {
        const s = g.createShader(type);
        g.shaderSource(s, src);
        g.compileShader(s);
        if (!g.getShaderParameter(s, g.COMPILE_STATUS)) throw new Error(g.getShaderInfoLog(s));
        return s;
      };
      const prog = g.createProgram();
      g.attachShader(prog, sh(g.VERTEX_SHADER, "attribute vec4 aPos;\nattribute vec4 aTex;\nuniform mat4 uSt;\nvarying vec2 vTex;\nvoid main() { gl_Position = aPos; vTex = (uSt * aTex).xy; }\n"));
      g.attachShader(prog, sh(g.FRAGMENT_SHADER, glsl));
      g.bindAttribLocation(prog, 0, "aPos");
      g.linkProgram(prog);
      if (!g.getProgramParameter(prog, g.LINK_STATUS)) throw new Error(g.getProgramInfoLog(prog));
      g.useProgram(prog);
      const buf = g.createBuffer();
      g.bindBuffer(g.ARRAY_BUFFER, buf);
      g.bufferData(g.ARRAY_BUFFER, new Float32Array([-1, -1, 1, -1, -1, 1, 1, 1]), g.STATIC_DRAW);
      g.vertexAttribPointer(0, 2, g.FLOAT, false, 0, 0);
      g.enableVertexAttribArray(0);
      const tex = g.createTexture();
      g.bindTexture(g.TEXTURE_2D, tex);
      g.pixelStorei(g.UNPACK_FLIP_Y_WEBGL, true);
      g.texImage2D(g.TEXTURE_2D, 0, g.RGBA, W, H, 0, g.RGBA, g.UNSIGNED_BYTE, new Uint8Array(pic));
      g.texParameteri(g.TEXTURE_2D, g.TEXTURE_MIN_FILTER, g.LINEAR);
      g.texParameteri(g.TEXTURE_2D, g.TEXTURE_MAG_FILTER, g.LINEAR);
      g.texParameteri(g.TEXTURE_2D, g.TEXTURE_WRAP_S, g.CLAMP_TO_EDGE);
      g.texParameteri(g.TEXTURE_2D, g.TEXTURE_WRAP_T, g.CLAMP_TO_EDGE);
      g.uniform1i(g.getUniformLocation(prog, "src"), 0);
      let o = 0;
      names.forEach((n, i) => {
        const loc = g.getUniformLocation(prog, n);
        const v = values.slice(o, o + sizes[i]);
        o += sizes[i];
        if (loc) g[`uniform${sizes[i]}fv`](loc, v);
      });
      g.viewport(0, 0, W, H);
      g.drawArrays(g.TRIANGLE_STRIP, 0, 4);
      const px = new Uint8Array(W * H * 4);
      g.readPixels(0, 0, W, H, g.RGBA, g.UNSIGNED_BYTE, px);
      const top = new Uint8Array(W * H * 4);
      for (let y = 0; y < H; y++) top.set(px.subarray((H - 1 - y) * W * 4, (H - y) * W * 4), y * W * 4);
      return Array.from(top);
    },
    { glsl: l.glsl || LOOK_GLSL, names: LOOK_UNIFORMS.map((u) => u.name), sizes: LOOK_UNIFORMS.map((u) => u.size), values, pic: Array.from(picture), W, H },
  );
}

function meanDiff(a, b) {
  let sum = 0;
  let n = 0;
  for (let i = 0; i < a.length; i += 4) {
    for (let c = 0; c < 3; c++) sum += Math.abs(a[i + c] - b[i + c]);
    n += 3;
  }
  return sum / n;
}

test("the GLSL takes the same uniforms as the SkSL", () => {
  assert.equal(LOOK_UNIFORMS.reduce((s, u) => s + u.size, 0), lookUniforms(lookParams({}), 10, 10, 1, 0, 0).length);
  assert.equal(liveLook({}).glsl, "", "a neutral look skips the shader");
  const l = liveLook({ filter: "mono", slim: 0.5 });
  assert.equal(l.values.length, l.sizes.reduce((s, n) => s + n, 0));
  assert.ok(l.slim);
  assert.ok(liveLook({ mask: "crown" }).slim, "masks need the encoder to track faces");
  // Looks without animated effects or masks get the lighter shader.
  assert.equal(liveLook({ filter: "mono" }).glsl, LOOK_GLSL_PLAIN);
  assert.ok(LOOK_GLSL_PLAIN.length < LOOK_GLSL.length - 1000);
  assert.equal(liveLook({ effect: "snow" }).glsl, LOOK_GLSL);
  assert.equal(liveLook({ mask: "cat" }).glsl, LOOK_GLSL);
});

test("GLSL looks match the preview shader", async () => {
  const looks = [{}, ...FILTERS.map((f) => ({ filter: f.id })), { smooth: 1 }, { brighten: 1, smooth: 0.5, filter: "golden" }, ...EFFECTS.filter((e) => e.id !== "grain").map((e) => ({ effect: e.id }))];
  for (const look of looks) {
    const d = meanDiff(await gl(look), skia(look));
    assert.ok(d < 2, `${JSON.stringify(look)} differs from the preview by ${d.toFixed(2)}/255`);
  }
  // Grain is random per pixel: compare its average only.
  const g = await gl({ effect: "grain" });
  const s = skia({ effect: "grain" });
  const avg = (a) => a.reduce((t, v, i) => (i % 4 === 3 ? t : t + v), 0) / ((a.length * 3) / 4);
  assert.ok(Math.abs(avg(g) - avg(s)) < 3, "grain keeps the brightness");
});

test("face slimming warps like the preview", async () => {
  const faces = [40, 50, 30, 0, 1];
  const look = { slim: 1 };
  const plain = skia({});
  const slimmed = await gl(look, faces);
  assert.ok(meanDiff(slimmed, plain) > 0.3, "the face is slimmed");
  const d = meanDiff(slimmed, skia(look, faces));
  assert.ok(d < 2, `slimmed face differs from the preview by ${d.toFixed(2)}/255`);
});

test("AR masks draw like the preview", async () => {
  const faces = [36, 64, 34, 0.26, 0.966];
  const plain = skia({});
  for (const m of MASKS) {
    const look = { mask: m.id };
    const drawn = await gl(look, faces);
    assert.ok(meanDiff(drawn, plain) > 0.05, `${m.id} draws something`);
    const d = meanDiff(drawn, skia(look, faces));
    assert.ok(d < 2, `${m.id} differs from the preview by ${d.toFixed(2)}/255`);
  }
});
