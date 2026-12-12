import data from "./countries.json";

// Country calling codes for phone fields. countries.json is generated from
// libphonenumber-js metadata (calling codes, a sample mobile number, whether
// the country dials a leading 0 domestically) with English names from
// Intl.DisplayNames; Hermes has no Intl.DisplayNames, so names are stored.

export type Country = { iso: string; name: string; dial: string; example?: string; trunk0?: boolean };

export const COUNTRIES: readonly Country[] = data.countries;

/** Ethiopia: Loop's home market (the Shop sells in ETB). */
export const DEFAULT_COUNTRY = "ET";

const byIso = new Map(COUNTRIES.map((c) => [c.iso, c]));
const mainForDial: Record<string, string> = data.main;

export function country(iso: string): Country {
  return byIso.get(iso) ?? byIso.get(DEFAULT_COUNTRY)!;
}

/** The flag emoji for an ISO 3166 alpha-2 code (regional indicator pair). */
export function flag(iso: string): string {
  return String.fromCodePoint(...[...iso.toUpperCase()].map((ch) => 0x1f1e6 + ch.charCodeAt(0) - 65));
}

const fold = (s: string) =>
  s
    .normalize("NFD")
    .replace(/[̀-ͯ]/g, "")
    .toLowerCase();

/**
 * Countries matching a search: by name (accents ignored, any word start),
 * by ISO code, or by calling code with or without "+". Name-prefix matches
 * come first.
 */
export function searchCountries(query: string): Country[] {
  const q = fold(query.trim());
  if (!q) return [...COUNTRIES];
  const digits = q.replace(/^\+/, "");
  if (/^\d+$/.test(digits)) return COUNTRIES.filter((c) => c.dial.startsWith(digits)).sort((a, b) => a.dial.length - b.dial.length);
  const starts: Country[] = [];
  const words: Country[] = [];
  for (const c of COUNTRIES) {
    const name = fold(c.name);
    if (name.startsWith(q) || c.iso.toLowerCase() === q) starts.push(c);
    else if (name.split(/[\s\-(),.'’&]+/).some((w) => w.startsWith(q))) words.push(c);
  }
  return [...starts, ...words];
}

/**
 * Split what was typed or pasted into the number field. A number that starts
 * with "+" or "00" names its own calling code, so the picker follows it
 * (keeping the current country when it shares that code, as +1 countries do).
 */
export function splitInternational(typed: string, current: string): { iso: string; national: string } | null {
  const digits = typed.replace(/[^\d+]/g, "");
  const intl = digits.startsWith("+") ? digits.slice(1) : digits.startsWith("00") ? digits.slice(2) : null;
  if (intl === null || intl.length < 4) return null;
  for (let len = 3; len >= 1; len--) {
    const dial = intl.slice(0, len);
    const main = mainForDial[dial];
    if (!main) continue;
    const iso = country(current).dial === dial ? current : main;
    return { iso, national: intl.slice(len) };
  }
  return null;
}

/**
 * The number in E.164 (+2519...), or null when it cannot be one. Drops the
 * domestic trunk 0 where the country uses one (0911 234567 in Ethiopia is
 * +251 911 234567) and keeps it where it is part of the number (Italy).
 */
export function toE164(iso: string, national: string): string | null {
  const c = country(iso);
  let n = national.replace(/\D/g, "");
  if (c.trunk0) n = n.replace(/^0/, "");
  const full = c.dial + n;
  if (n.length < 4 || full.length > 15) return null;
  return `+${full}`;
}
