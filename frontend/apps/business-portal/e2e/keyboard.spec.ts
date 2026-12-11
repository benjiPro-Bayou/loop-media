import { expect, test } from "@playwright/test";
import { expectUsableStops, tabStops } from "../../web-client/e2e/keyboard";
import { resetOtp, staffSignIn } from "../../web-client/e2e/stack";

test("the business portal works with the keyboard alone", async ({ page }) => {
  resetOtp("staff");
  await page.goto("/");
  await staffSignIn(page, "staff");
  await expect(page.getByRole("heading", { name: "Ads operations" })).toBeVisible();
  await page.waitForLoadState("networkidle");
  expectUsableStops(await tabStops(page), "ads operations", 4);
});
