// Money helpers. Amounts travel as integers in the currency's minor unit
// (cents for USD); never floating point.

/** Digits after the decimal point for a currency (2 for USD, 0 for JPY). */
export function minorDigits(currency: string): number {
  try {
    return new Intl.NumberFormat("en", { style: "currency", currency }).resolvedOptions().maximumFractionDigits ?? 2;
  } catch {
    return 2;
  }
}

/** "1284.6" in USD → 128460. Returns null for anything that is not a positive amount with at most the currency's digits. */
export function toMinorUnits(input: string, currency: string): number | null {
  const digits = minorDigits(currency);
  const t = input.trim().replace(/,/g, "");
  const m = /^(\d{1,13})(?:\.(\d+))?$/.exec(t);
  if (!m) return null;
  const frac = m[2] ?? "";
  if (frac.length > digits) return null;
  const minor = BigInt(m[1]!) * 10n ** BigInt(digits) + BigInt(frac.padEnd(digits, "0") || "0");
  if (minor < 1n || minor > BigInt(Number.MAX_SAFE_INTEGER)) return null;
  return Number(minor);
}

export function formatMoney(minor: number, currency: string, locale?: string): string {
  const digits = minorDigits(currency);
  const whole = BigInt(minor) / 10n ** BigInt(digits);
  const frac = BigInt(minor) % 10n ** BigInt(digits);
  // Format the whole part and fraction separately so large values stay exact.
  const f = new Intl.NumberFormat(locale, { style: "currency", currency, minimumFractionDigits: digits, maximumFractionDigits: digits });
  const parts = f.formatToParts(0);
  return parts
    .map((p) => {
      if (p.type === "integer") return new Intl.NumberFormat(locale, { useGrouping: true }).format(whole);
      if (p.type === "fraction") return frac.toString().padStart(digits, "0");
      return p.value;
    })
    .join("");
}
