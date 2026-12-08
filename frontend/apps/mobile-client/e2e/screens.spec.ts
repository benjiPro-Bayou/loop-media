import { expect, test } from "@playwright/test";
import { devPassword } from "../../web-client/e2e/stack";

// Screenshots for design review (not assertions on pixels). Set
// LOOP_SHOTS_DIR to keep them.
const dir = process.env.LOOP_SHOTS_DIR;
test.skip(!dir, "LOOP_SHOTS_DIR not set");

test("screens", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByText("Short videos from people worth watching.")).toBeVisible();
  await page.screenshot({ path: `${dir}/m01_welcome.png` });
  const [popup] = await Promise.all([page.waitForEvent("popup"), page.getByRole("button", { name: "Use phone or email" }).click()]);
  if (await popup.locator("#username").waitFor({ timeout: 10_000 }).then(() => true, () => false)) {
    await popup.locator("#username").fill("creator");
    await popup.locator("#password").fill(devPassword("creator"));
    await popup.locator("#kc-login").click();
  }
  await expect(page.getByRole("tab", { name: "For You" })).toBeVisible();
  await page.waitForTimeout(800);
  await page.screenshot({ path: `${dir}/m04_feed.png` });
  await page.getByRole("button", { name: "Comments" }).first().click();
  await page.waitForTimeout(800);
  await page.screenshot({ path: `${dir}/m05_comments.png` });
});
