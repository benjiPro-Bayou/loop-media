import { expect, test } from "@playwright/test";
import { expectAccessible } from "./a11y";
import { devPassword } from "./stack";

test("creator opens Seller Center and applies to sell, or sees their products", async ({ page }) => {
  await page.goto("/");
  await page.locator("#username").fill("creator");
  await page.locator("#password").fill(devPassword("creator"));
  await page.locator("#kc-login").click();
  await expect(page.getByRole("tab", { name: "For You" })).toBeVisible();

  // The web client keeps tokens in memory, so navigate inside the app.
  await page.getByRole("link", { name: "Seller Center" }).click();
  const apply = page.getByRole("heading", { name: "Sell on Loop" });
  const products = page.getByRole("heading", { name: "Products", exact: true });
  await expect(apply.or(products)).toBeVisible();
  if (await apply.isVisible()) {
    const button = page.getByRole("button", { name: /Apply to sell|Save application/ });
    if (await button.isVisible()) {
      await page.getByLabel("Shop name").fill("E2E Leather");
      await page.getByLabel(/Country/).fill("ET");
      await page.getByLabel(/Currency/).selectOption("ETB");
      await button.click();
      await expect(page.getByRole("status")).toContainText("waiting for review");
    }
  } else {
    await expect(page.getByRole("tab", { name: "All" })).toBeVisible();
  }
  await page.waitForLoadState("networkidle");
  await expectAccessible(page, "web-seller-center");
});
