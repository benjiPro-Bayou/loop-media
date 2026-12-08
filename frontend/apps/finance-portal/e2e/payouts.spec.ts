import { randomUUID } from "node:crypto";
import { expect, test } from "@playwright/test";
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
  await expect(maker.getByText("Needs checker")).toBeVisible();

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
  await checker.getByLabel("Approve a payout by ID").fill(id);
  await checker.getByRole("button", { name: "Approve payout" }).click();
  await expect(checker.getByRole("row", { name: new RegExp(payee) })).toContainText("Approved");
  await ctx.close();
});
