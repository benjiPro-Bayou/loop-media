import { expect, test } from "@playwright/test";
import { expectUsableStops, tabStops, tabTo } from "../../web-client/e2e/keyboard";
import { resetOtp, staffSignIn } from "../../web-client/e2e/stack";

test("the finance portal works with the keyboard alone", async ({ page }) => {
  resetOtp("finance");
  await page.goto("/");
  await staffSignIn(page, "finance");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await tabTo(page, "Payouts");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "Creator payouts" })).toBeVisible();
  await page.waitForLoadState("networkidle");
  expectUsableStops(await tabStops(page), "payouts", 4);

  await tabTo(page, "Overview");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "Treasury overview" })).toBeVisible();
  await page.waitForLoadState("networkidle");
  expectUsableStops(await tabStops(page), "overview", 4);
});
