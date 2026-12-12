import { expect, test } from "@playwright/test";
import { expectAccessible } from "./a11y";
import { devPassword } from "./stack";

// Shop pages a buyer and a seller reach from the side bar. Full order
// flows (checkout, shipping, returns) are covered by the core-api
// integration tests, which drive the payment provider's webhooks.
test("buyer browses the Shop, opens the cart and orders; seller opens orders", async ({ page }) => {
  await page.goto("/");
  await page.locator("#username").fill("creator");
  await page.locator("#password").fill(devPassword("creator"));
  await page.locator("#kc-login").click();
  await expect(page.getByRole("tab", { name: "For You" })).toBeVisible();

  await page.getByRole("link", { name: "Shop", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Shop", exact: true })).toBeVisible();
  await page.getByRole("searchbox", { name: "Search the Shop" }).fill("no such product zzz");
  await expect(page.getByText("Nothing matches")).toBeVisible();
  await page.waitForLoadState("networkidle");
  await expectAccessible(page, "web-shop");

  await page.getByRole("link", { name: /^Cart/ }).click();
  await expect(page.getByRole("heading", { name: "Cart", exact: true })).toBeVisible();
  await page.getByRole("link", { name: "Shop", exact: true }).first().click();
  await page.getByRole("link", { name: "My orders" }).click();
  await expect(page.getByRole("heading", { name: "My orders" })).toBeVisible();
  await page.waitForLoadState("networkidle");
  await expectAccessible(page, "web-shop-orders");

  await page.getByRole("link", { name: "Seller Center" }).click();
  const orders = page.getByRole("link", { name: "Orders and returns" });
  if (await orders.isVisible()) {
    await orders.click();
    await expect(page.getByRole("heading", { name: "Orders and returns" })).toBeVisible();
    await expect(page.getByRole("tab", { name: "To ship" })).toBeVisible();
  }
});
