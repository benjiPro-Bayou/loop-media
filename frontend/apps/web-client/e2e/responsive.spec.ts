import { expect, test, type Page } from "@playwright/test";
import { expectAccessible } from "./a11y";
import { devPassword } from "./stack";

// The web client at phone, tablet and desktop widths: nothing scrolls
// sideways and the navigation that fits the width is shown. Screenshots go
// to test-results/ for review.
export const sizes = [
  { name: "phone", width: 390, height: 844 },
  { name: "tablet", width: 820, height: 1180 },
  { name: "desktop", width: 1440, height: 900 },
] as const;

async function noSidewaysScroll(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
  expect(overflow, "page scrolls sideways").toBeLessThanOrEqual(0);
}

test("feed, video page and upload studio fit phone, tablet and desktop", async ({ page }) => {
  await page.goto("/");
  await page.locator("#username").fill("creator");
  await page.locator("#password").fill(devPassword("creator"));
  await page.locator("#kc-login").click();
  await expect(page.getByRole("tab", { name: "For You" })).toBeVisible();

  for (const s of sizes) {
    await page.setViewportSize({ width: s.width, height: s.height });
    await page.goto("/");
    await expect(page.getByRole("tab", { name: "For You" })).toBeVisible();
    await page.waitForLoadState("networkidle");
    await noSidewaysScroll(page);
    await page.screenshot({ path: `test-results/responsive/web-feed-${s.name}.png` });
    await expectAccessible(page, `web-feed-${s.name}`);

    const first = page.getByRole("link", { name: "Comments" });
    await first.click();
    await expect(page.getByRole("list", { name: "Comments" })).toBeVisible();
    await page.waitForLoadState("networkidle");
    await noSidewaysScroll(page);
    await page.screenshot({ path: `test-results/responsive/web-video-${s.name}.png` });
    await expectAccessible(page, `web-video-${s.name}`);

    await page.goto("/upload");
    await expect(page.getByText("Select a video to upload")).toBeVisible();
    await noSidewaysScroll(page);
    await page.screenshot({ path: `test-results/responsive/web-upload-${s.name}.png`, fullPage: true });
    await expectAccessible(page, `web-upload-${s.name}`);
  }
});
