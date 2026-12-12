import { expect, test } from "@playwright/test";
import { expectAccessible } from "../../web-client/e2e/a11y";
import { resetOtp, staffSignIn } from "../../web-client/e2e/stack";

// Coins and gifts (ADR 0034): finance sees coin sales and the price list,
// adds a birr pack and takes it off sale again.
test("coin price list: add and retire an ETB pack", async ({ browser }) => {
  resetOtp("finance");
  const coins = 100_000 + Math.floor(Math.random() * 800_000); // a size no other run uses
  const ctx = await browser.newContext(); // axe needs a context it owns
  const page = await ctx.newPage();
  await page.goto("/");
  await staffSignIn(page, "finance");
  await page.getByRole("link", { name: "Coins and gifts" }).click();
  await expect(page.getByRole("heading", { name: "Coins and gifts" })).toBeVisible();
  const packs = page.getByRole("region", { name: "Coin packs table" });
  await expect(packs.getByRole("row", { name: /ETB/ }).first()).toBeVisible();
  await expect(packs.getByRole("row", { name: /USD/ }).first()).toBeVisible();

  const form = page.getByRole("form", { name: "Add a pack" });
  await form.getByLabel("Coins").fill(String(coins));
  await form.getByLabel("Price").fill("25000");
  const [res] = await Promise.all([
    page.waitForResponse((r) => r.url().endsWith("/finance/coin-packs") && r.request().method() === "POST"),
    form.getByRole("button", { name: "Add pack" }).click(),
  ]);
  expect(res.status()).toBe(201);
  expect(res.request().headers()["idempotency-key"]).toMatch(/^[0-9a-f-]{36}$/);
  await expect(page.getByRole("status")).toContainText(`Added ${coins.toLocaleString("en")} coins`);
  await page.waitForLoadState("networkidle");
  await expectAccessible(page, "finance-coins");

  await page.getByRole("button", { name: `Retire the ${coins} coin ETB pack` }).click();
  await expect(page.getByRole("status")).toContainText(`Retired the ${coins.toLocaleString("en")}-coin pack`);
  await expect(page.getByRole("button", { name: `Retire the ${coins} coin ETB pack` })).toHaveCount(0);
  await ctx.close();
});
