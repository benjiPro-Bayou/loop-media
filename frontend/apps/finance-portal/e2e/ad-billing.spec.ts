import { expect, test } from "@playwright/test";
import { expectAccessible } from "../../web-client/e2e/a11y";
import { resetOtp, seedAdvertiser, staffSignIn } from "../../web-client/e2e/stack";

// Advertiser billing (ADR 0019 "Billing and categories"): finance records a
// bank transfer, one finance user sets a credit line and another approves it.
test("advertiser top-up and credit line with maker-checker", async ({ browser }) => {
  resetOtp("finance");
  resetOtp("finance-approver");
  const name = `Billing Co ${Date.now()}`;
  seedAdvertiser(name);

  const makerCtx = await browser.newContext(); // axe needs a context it owns
  const maker = await makerCtx.newPage();
  await maker.goto("/");
  await staffSignIn(maker, "finance");
  await maker.getByRole("link", { name: "Advertiser billing" }).click();
  await expect(maker.getByRole("heading", { name: "Advertiser billing" })).toBeVisible();
  await maker.getByRole("button", { name: `Billing for ${name}` }).click();

  const topUp = maker.getByRole("form", { name: "Record a bank transfer" });
  await topUp.getByLabel("Amount").fill("1500");
  await topUp.getByLabel("Bank reference").fill("TRF-E2E-1");
  const [res] = await Promise.all([
    maker.waitForResponse((r) => r.url().endsWith("/top-ups") && r.request().method() === "POST"),
    topUp.getByRole("button", { name: "Record top-up" }).click(),
  ]);
  expect(res.status()).toBe(201);
  expect(res.request().headers()["idempotency-key"]).toMatch(/^[0-9a-f-]{36}$/);
  await expect(maker.getByRole("status")).toContainText(`Recorded $1,500.00 for ${name}.`);
  const table = maker.getByRole("region", { name: `${name} billing table` });
  await expect(table.getByRole("row", { name: /USD/ })).toContainText("$1,500.00");

  const credit = maker.getByRole("form", { name: "Set a credit line" });
  await credit.getByLabel("Amount").fill("500");
  await credit.getByRole("button", { name: "Send for approval" }).click();
  await expect(table.getByRole("row", { name: /USD/ })).toContainText("$500.00 awaiting approval");
  const label = `${name}: $500.00`;
  await expect(maker.getByText(label)).toBeVisible();
  await expect(maker.getByRole("button", { name: `Approve ${label}` })).toHaveCount(0);
  await maker.waitForLoadState("networkidle");
  await expectAccessible(maker, "finance-ad-billing");

  const ctx = await browser.newContext();
  const checker = await ctx.newPage();
  await checker.goto("/");
  await staffSignIn(checker, "finance-approver");
  await checker.getByRole("link", { name: "Advertiser billing" }).click();
  await checker.getByRole("button", { name: `Approve ${label}` }).click();
  await expect(checker.getByText(label)).toHaveCount(0);
  await checker.getByRole("button", { name: `Billing for ${name}` }).click();
  const row = checker.getByRole("region", { name: `${name} billing table` }).getByRole("row", { name: /USD/ });
  await expect(row).toContainText("$2,000.00"); // available: prepaid + credit line
  await ctx.close();
  await makerCtx.close();
});
