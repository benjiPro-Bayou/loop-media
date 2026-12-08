import { describe, expect, it } from "vitest";
import { formatMoney, toMinorUnits } from "./money";

describe("toMinorUnits", () => {
  it("converts decimal input exactly", () => {
    expect(toMinorUnits("1284.6", "USD")).toBe(128460);
    expect(toMinorUnits("0.01", "USD")).toBe(1);
    expect(toMinorUnits("1,000", "USD")).toBe(100000);
    expect(toMinorUnits("500", "JPY")).toBe(500);
  });
  it("rejects zero, negatives, extra digits and junk", () => {
    for (const v of ["0", "-1", "1.001", "abc", "", "1e3", "0.00"]) expect(toMinorUnits(v, "USD")).toBeNull();
    expect(toMinorUnits("1.5", "JPY")).toBeNull();
  });
});

describe("formatMoney", () => {
  it("formats minor units", () => {
    expect(formatMoney(128460, "USD", "en-US")).toBe("$1,284.60");
    expect(formatMoney(500, "JPY", "en-US")).toBe("¥500");
  });
});
