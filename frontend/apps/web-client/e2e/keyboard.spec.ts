import { expect, test } from "@playwright/test";
import { expectUsableStops, tabStops, tabTo } from "./keyboard";
import { devPassword } from "./stack";

// Keyboard only: sign in, move around the app and open pages without a
// mouse. Every tab stop is visible, named and shows a focus indicator.
test("the web app works with the keyboard alone", async ({ page }) => {
  await page.goto("/");
  await page.locator("#username").focus();
  await page.keyboard.type("creator");
  await page.keyboard.press("Tab");
  await page.keyboard.type(devPassword("creator"));
  await page.keyboard.press("Enter");
  await expect(page.getByRole("tab", { name: "For You" })).toBeVisible();
  await page.waitForLoadState("networkidle");

  expectUsableStops(await tabStops(page), "feed", 6);

  // Reach Upload with Tab and open it with Enter.
  await tabTo(page, "Upload");
  await page.keyboard.press("Enter");
  await expect(page.getByText("Select a video to upload")).toBeVisible();
  await page.waitForLoadState("networkidle");
  expectUsableStops(await tabStops(page), "upload", 3);
});
