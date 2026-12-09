import { expect, test } from "@playwright/test";
import { expectAccessible } from "../../web-client/e2e/a11y";
import { resetOtp, staffSignIn } from "../../web-client/e2e/stack";

// The portal at phone, tablet and desktop widths: the page never scrolls
// sideways (wide tables scroll inside their card). Screenshots go to
// test-results/responsive/ for review.
const sizes = [
  { name: "phone", width: 390, height: 844 },
  { name: "tablet", width: 820, height: 1180 },
  { name: "desktop", width: 1440, height: 900 },
] as const;

test("The support desk fits phone, tablet and desktop", async ({ page }) => {
  resetOtp("staff");
  await page.goto("/");
  await staffSignIn(page, "staff");
  await expect(page.getByRole("heading", { name: "Support desk" })).toBeVisible();
  for (const s of sizes) {
    await page.setViewportSize({ width: s.width, height: s.height });
    await page.waitForLoadState("networkidle");
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
    expect(overflow, `page scrolls sideways at ${s.name} width`).toBeLessThanOrEqual(0);
    await page.screenshot({ path: `test-results/responsive/helpdesk-portal-${s.name}.png`, fullPage: true });
    await expectAccessible(page, `${"helpdesk-portal"}-${s.name}`);
  }
});
