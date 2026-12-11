import { expect, type Page } from "@playwright/test";

/** The element's name as a screen reader would read it (roughly): its
 * label, else its text without aria-hidden parts (icon ligatures). */
const NAME_OF = `(el) => {
  const by = el.getAttribute("aria-labelledby");
  if (by) return by.split(/\\s+/).map((id) => document.getElementById(id)?.textContent ?? "").join(" ");
  if (el.getAttribute("aria-label")) return el.getAttribute("aria-label");
  const label = el.labels?.[0];
  if (label) {
    const l = label.cloneNode(true);
    l.querySelectorAll("input, select, textarea, [aria-hidden=true]").forEach((n) => n.remove());
    if (l.textContent.trim()) return l.textContent;
  }
  const c = el.cloneNode(true);
  c.querySelectorAll("[aria-hidden=true]").forEach((n) => n.remove());
  return c.textContent || el.getAttribute("title") || el.getAttribute("placeholder") || el.getAttribute("alt") || "";
}`;

/** One element reached with Tab. */
export interface TabStop {
  name: string;
  role: string;
  visible: boolean;
  focusRing: boolean;
}

/**
 * Presses Tab until focus comes back to where it started (or max presses)
 * and describes every element that received focus. WCAG 2.1.1 (keyboard),
 * 2.4.3 (focus order, no trap) and 2.4.7 (focus visible).
 */
export async function tabStops(page: Page, max = 80): Promise<TabStop[]> {
  await focusStart(page);
  const stops: TabStop[] = [];
  const seen = new Set<string>();
  for (let i = 0; i < max; i++) {
    await page.keyboard.press("Tab");
    const stop = await page.evaluate((nameOf) => {
      const el = document.activeElement as HTMLElement | null;
      if (!el || el === document.body) return null;
      const label = (new Function(`return ${nameOf}`)()(el) as string).trim().replace(/\s+/g, " ");
      const r = el.getBoundingClientRect();
      const cs = getComputedStyle(el);
      const ring = (cs.outlineStyle !== "none" && parseFloat(cs.outlineWidth) > 0) || cs.boxShadow !== "none";
      // A stable key: the element's path in the document.
      const path: string[] = [];
      for (let n: Element | null = el; n && n !== document.body; n = n.parentElement) {
        path.unshift(`${n.tagName}:${Array.prototype.indexOf.call(n.parentElement?.children ?? [], n)}`);
      }
      return {
        key: path.join("/"),
        name: label.slice(0, 80),
        role: el.getAttribute("role") || el.tagName.toLowerCase(),
        visible: r.width > 0 && r.height > 0 && cs.visibility !== "hidden",
        focusRing: ring,
      };
    }, NAME_OF);
    if (!stop) {
      if (stops.length) break; // focus left the page: the cycle is complete
      continue;
    }
    if (seen.has(stop.key)) break;
    seen.add(stop.key);
    const { key: _key, ...rest } = stop;
    stops.push(rest);
  }
  return stops;
}

/**
 * Moves the keyboard's starting point to the top of the page, as after a
 * fresh load: the next Tab goes to the first tab stop. (Focusing body is
 * not enough: browsers continue from the last focused element.)
 */
export async function focusStart(page: Page) {
  await page.evaluate(() => {
    let s = document.getElementById("kb-start");
    if (!s) {
      s = document.createElement("div");
      s.id = "kb-start";
      s.tabIndex = -1;
      document.body.prepend(s);
    }
    s.focus();
  });
}

/** Every stop is visible, named, and shows where focus is. */
export function expectUsableStops(stops: TabStop[], where: string, atLeast: number) {
  expect(stops.length, `${where}: tab stops`).toBeGreaterThanOrEqual(atLeast);
  const bad = stops.filter((s) => !s.visible || !s.name || !s.focusRing);
  expect(bad, `${where}: stops that are hidden, unnamed or have no focus indicator`).toEqual([]);
}

/** Presses Tab until the focused element has this accessible name. */
export async function tabTo(page: Page, name: string | RegExp, max = 80) {
  await focusStart(page);
  for (let i = 0; i < max; i++) {
    await page.keyboard.press("Tab");
    const label = await page.evaluate((nameOf) => {
      const el = document.activeElement as HTMLElement | null;
      return el ? (new Function(`return ${nameOf}`)()(el) as string).trim().replace(/\s+/g, " ") : "";
    }, NAME_OF);
    if (typeof name === "string" ? label === name : name.test(label)) return;
  }
  throw new Error(`no tab stop named ${name}`);
}
