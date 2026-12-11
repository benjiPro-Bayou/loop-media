import { expect, test } from "@playwright/test";
import { expectUsableStops, tabStops, tabTo } from "../../web-client/e2e/keyboard";
import { resetOtp, staffSignIn } from "../../web-client/e2e/stack";

// Keyboard only after sign-in: every tab stop is visible, named and shows
// focus; nav links and filters work with Tab, arrows and Enter.
test("the admin portal works with the keyboard alone", async ({ page }) => {
  resetOtp("admin");
  await page.goto("/");
  await staffSignIn(page, "admin");
  await expect(page.getByRole("heading", { name: "Connectors" })).toBeVisible();
  await page.waitForLoadState("networkidle");
  expectUsableStops(await tabStops(page), "connectors", 6);

  await tabTo(page, "Audit trail");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "Audit trail" })).toBeVisible();
  await page.waitForLoadState("networkidle");
  expectUsableStops(await tabStops(page), "audit trail", 5);

  // Pick a filter with the arrow keys and apply it with Enter.
  await tabTo(page, "Action");
  await page.keyboard.press("ArrowDown");
  await expect(page.getByLabel("Action")).not.toHaveValue("");
  await tabTo(page, "Apply");
  await page.keyboard.press("Enter");
  await page.waitForLoadState("networkidle");
  await expect(page.getByRole("region", { name: "Audit events" })).toBeVisible();

  // Tabs follow the ARIA pattern: one tab stop, arrow keys switch tabs.
  await tabTo(page, "Roles & access");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "Roles & access" })).toBeVisible();
  await page.getByRole("tab", { selected: true }).focus();
  await page.keyboard.press("ArrowRight");
  await expect(page.getByRole("tab").nth(1)).toBeFocused();
  await expect(page.getByRole("tab").nth(1)).toHaveAttribute("aria-selected", "true");
  await page.waitForLoadState("networkidle");
  expectUsableStops(await tabStops(page), "roles", 8);
});
