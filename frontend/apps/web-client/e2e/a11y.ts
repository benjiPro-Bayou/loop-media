import AxeBuilder from "@axe-core/playwright";
import { expect, type Page } from "@playwright/test";
import { mkdirSync, writeFileSync } from "node:fs";

/**
 * Runs axe-core (WCAG 2.0, 2.1 and 2.2 A and AA rules) on the page. Serious
 * and critical violations fail the test; every finding is written to
 * test-results/a11y/<name>.json for the accessibility report.
 */
export async function expectAccessible(page: Page, name: string): Promise<void> {
  // Next streams page metadata after the body, so a scan right after a load
  // can run before <title> arrives; a page that never gets one still fails.
  await expect(page, `${name}: page has a title`).toHaveTitle(/\S/);
  const result = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
  mkdirSync("test-results/a11y", { recursive: true });
  const findings = result.violations.map((v) => ({ id: v.id, impact: v.impact, help: v.help, nodes: v.nodes.map((n) => n.target.join(" ")) }));
  writeFileSync(`test-results/a11y/${name}.json`, JSON.stringify(findings, null, 2));
  const blocking = findings.filter((f) => f.impact === "serious" || f.impact === "critical");
  expect(blocking, `${name}: ${blocking.map((b) => `${b.id} (${b.nodes.length})`).join(", ")}`).toEqual([]);
}
