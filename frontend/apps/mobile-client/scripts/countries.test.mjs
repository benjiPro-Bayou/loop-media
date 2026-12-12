// Checks the phone country-code helpers (src/lib/countries.ts): the data
// covers every country once, search finds by name, ISO and digits, pasted
// international numbers move the picker, and E.164 drops the trunk 0 only
// where the country uses one.
import assert from "node:assert/strict";
import { copyFileSync, mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { test } from "node:test";
import { fileURLToPath, pathToFileURL } from "node:url";

const require = createRequire(import.meta.url);
const ts = require("typescript");
const lib = join(dirname(fileURLToPath(import.meta.url)), "../src/lib");
const out = mkdtempSync(join(tmpdir(), "countries-"));
copyFileSync(join(lib, "countries.json"), join(out, "countries.json"));
const src = readFileSync(join(lib, "countries.ts"), "utf8").replace('from "./countries.json"', 'from "./countries.json" with { type: "json" }');
const js = ts.transpileModule(src, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText;
writeFileSync(join(out, "countries.mjs"), js);
const m = await import(pathToFileURL(join(out, "countries.mjs")).href);

test("every country once, Ethiopia is the default", () => {
  const isos = m.COUNTRIES.map((c) => c.iso);
  assert.equal(new Set(isos).size, isos.length);
  assert.ok(isos.length >= 240);
  for (const c of m.COUNTRIES) assert.match(c.dial, /^\d{1,3}$/, c.iso);
  assert.equal(m.DEFAULT_COUNTRY, "ET");
  assert.deepEqual({ ...m.country("ET") }, { iso: "ET", name: "Ethiopia", dial: "251", example: "91 123 4567", trunk0: true });
  assert.equal(m.country("??").iso, "ET");
});

test("flags", () => {
  assert.equal(m.flag("ET"), "🇪🇹");
  assert.equal(m.flag("us"), "🇺🇸");
});

test("search by name, accents, ISO and calling code", () => {
  assert.equal(m.searchCountries("ethi")[0].iso, "ET");
  assert.equal(m.searchCountries("aland")[0].iso, "AX");
  assert.ok(m.searchCountries("kingdom").some((c) => c.iso === "GB"));
  assert.equal(m.searchCountries("de")[0].name.startsWith("De"), true);
  assert.equal(m.searchCountries("+251")[0].iso, "ET");
  assert.equal(m.searchCountries("25").every((c) => c.dial.startsWith("25")), true);
  assert.deepEqual(m.searchCountries("zzzz"), []);
  assert.equal(m.searchCountries("").length, m.COUNTRIES.length);
});

test("pasted international numbers pick the country", () => {
  assert.deepEqual(m.splitInternational("+251 911 234 567", "US"), { iso: "ET", national: "911234567" });
  assert.deepEqual(m.splitInternational("00447400123456", "ET"), { iso: "GB", national: "7400123456" });
  assert.deepEqual(m.splitInternational("+1 416 555 0123", "CA"), { iso: "CA", national: "4165550123" });
  assert.deepEqual(m.splitInternational("+1 201 555 0123", "ET"), { iso: "US", national: "2015550123" });
  assert.equal(m.splitInternational("0911234567", "ET"), null);
  assert.equal(m.splitInternational("+25", "ET"), null);
});

test("E.164 with trunk prefixes", () => {
  assert.equal(m.toE164("ET", "0911 234 567"), "+251911234567");
  assert.equal(m.toE164("ET", "911234567"), "+251911234567");
  assert.equal(m.toE164("IT", "06 1234 5678"), "+390612345678");
  assert.equal(m.toE164("US", "(201) 555-0123"), "+12015550123");
  assert.equal(m.toE164("ET", "12"), null);
  assert.equal(m.toE164("ET", "1234567890123"), null);
});
