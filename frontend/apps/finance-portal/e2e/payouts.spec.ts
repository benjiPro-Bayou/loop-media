import { randomUUID } from "node:crypto";
import { expect, test } from "@playwright/test";
import { expectAccessible } from "../../web-client/e2e/a11y";
import { credit, resetOtp, staffSignIn } from "../../web-client/e2e/stack";

test("payout maker-checker: the requester cannot approve, a second finance user can", async ({ browser }) => {
  resetOtp("finance");
  resetOtp("finance-approver");
  const payee = randomUUID();
  credit(payee, "USD", 50_000);

  // Maker
  const maker = await browser.newPage();
  await maker.goto("/");
  await staffSignIn(maker, "finance");
  await expect(maker.getByRole("heading", { name: "Treasury overview" })).toBeVisible();
  await maker.getByRole("link", { name: "Payouts", exact: true }).click();
  await expect(maker.getByRole("heading", { name: "Creator payouts" })).toBeVisible();
  await maker.getByLabel("Payee user ID").fill(payee);
  await maker.getByLabel("Amount").fill("123.45");
  await maker.getByLabel("Reference").fill("Weekly creator payout");
  const [res] = await Promise.all([
    maker.waitForResponse((r) => r.url().endsWith("/v1/payouts") && r.request().method() === "POST"),
    maker.getByRole("button", { name: "Request", exact: true }).click(),
  ]);
  expect(res.status()).toBe(201);
  expect(res.request().headers()["idempotency-key"]).toMatch(/^[0-9a-f-]{36}$/);
  const { id } = (await res.json()) as { id: string };
  const row = maker.getByRole("row", { name: new RegExp(payee) });
  await expect(row).toContainText("$123.45");
  await expect(row).toContainText("Awaiting approval");
  await expect(maker.getByText("Needs checker").first()).toBeVisible(); // other runs may leave payouts waiting too

  // The maker tries to approve their own payout.
  await maker.getByLabel("Approve a payout by ID").fill(id);
  await maker.getByRole("button", { name: "Approve payout" }).click();
  await expect(maker.getByRole("alert")).toContainText("another finance user must approve it");

  // More than the balance is refused by the ledger.
  await maker.getByLabel("Payee user ID").fill(payee);
  await maker.getByLabel("Amount").fill("400");
  await maker.getByLabel("Reference").fill("Too much");
  await maker.getByRole("button", { name: "Request", exact: true }).click();
  await expect(maker.getByRole("alert").first()).toContainText(/balance/i);

  // Checker, in a separate browser session.
  const ctx = await browser.newContext();
  const checker = await ctx.newPage();
  await checker.goto("/");
  await staffSignIn(checker, "finance-approver");
  await checker.getByRole("link", { name: "Payouts", exact: true }).click();
  // The payout waiting for a checker is listed with an Approve button.
  await expect(checker.getByRole("row", { name: new RegExp(payee) })).toContainText("Awaiting approval");
  await checker.getByLabel("Approve a payout by ID").fill(id);
  await checker.getByRole("button", { name: "Approve payout" }).click();
  await expect(checker.getByRole("row", { name: new RegExp(payee) })).toContainText("Approved");
  await ctx.close();
});

test("overview, payees and journal show the ledger", async ({ page }) => {
  resetOtp("finance");
  const payee = randomUUID();
  credit(payee, "USD", 12_345);
  await page.goto("/");
  await staffSignIn(page, "finance");
  await expect(page.getByRole("heading", { name: "Treasury overview" })).toBeVisible();
  await expect(page.getByRole("cell", { name: "USD", exact: true })).toBeVisible();
  await page.waitForLoadState("networkidle");
  await expectAccessible(page, "finance-overview");

  await page.getByRole("link", { name: "Payees" }).click();
  await page.getByLabel("Payee user ID").fill(payee);
  await page.getByRole("button", { name: "Find" }).click();
  await expect(page.getByRole("row", { name: new RegExp(payee) })).toContainText("$123.45");
  await expectAccessible(page, "finance-payees");

  await page.getByRole("link", { name: "Ledger journal" }).click();
  await expect(page.getByRole("heading", { name: "Journal entries" })).toBeVisible();
  await expect(page.getByText("Credit (development)").first()).toBeVisible();
  await expectAccessible(page, "finance-journal");
});
