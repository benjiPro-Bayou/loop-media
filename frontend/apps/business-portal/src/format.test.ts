import { describe, expect, it } from "vitest";
import { countriesLabel, day, parseCountries } from "./format";

describe("parseCountries", () => {
  it("normalises, de-duplicates and sorts", () => expect(parseCountries("us, ca  US")).toEqual(["CA", "US"]));
  it("rejects anything that is not a two-letter code", () => {
    expect(parseCountries("USA")).toBeNull();
    expect(parseCountries("")).toBeNull();
  });
});

it("shortens long country lists", () => expect(countriesLabel(["CA", "DE", "FR", "US"])).toBe("CA, DE, FR +1"));
it("formats plain dates without a time zone shift", () => expect(day("2027-01-01")).toBe("Jan 1, 2027"));
