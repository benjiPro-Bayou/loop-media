import { expect, test } from "@playwright/test";
import { expectUsableStops, tabStops } from "../../web-client/e2e/keyboard";
import { resetOtp, staffSignIn } from "../../web-client/e2e/stack";

test("the support desk works with the keyboard alone", async ({ page }) => {
  resetOtp("staff");
  await page.goto("/");
  await staffSignIn(page, "staff");
  await expect(page.getByRole("heading", { name: "Support desk" })).toBeVisible();
  await page.waitForLoadState("networkidle");
  expectUsableStops(await tabStops(page), "queue", 3);

  // Tabs follow the ARIA pattern: arrow keys move between them.
  await page.getByRole("tab", { selected: true }).focus();
  await page.keyboard.press("Home");
  await expect(page.getByRole("tab").first()).toBeFocused();
  await page.keyboard.press("ArrowRight");
  await expect(page.getByRole("tab").nth(1)).toBeFocused();
  await expect(page.getByRole("tab").nth(1)).toHaveAttribute("aria-selected", "true");
});
