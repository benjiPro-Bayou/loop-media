import { expect, test } from "@playwright/test";
import { expectAccessible } from "../../web-client/e2e/a11y";
import { resetOtp, staffSignIn } from "../../web-client/e2e/stack";

test("moderator builds a keyword list and a rule, tests it and turns it off", async ({ page }) => {
  const word = `zq${Date.now().toString(36)}`;
  const code = `KW-E2E-${word.slice(-6).toUpperCase()}`;
  resetOtp("staff");
  await page.goto("/");
  await staffSignIn(page, "staff");
  await page.getByRole("link", { name: "Rules & filters" }).click();
  await expect(page.getByRole("heading", { name: "Rules & filters" })).toBeVisible();

  // Keyword lists: create one with a wildcard term.
  await page.getByRole("tab", { name: /Keyword lists/ }).click();
  await page.getByRole("button", { name: "New keyword list" }).click();
  await page.getByLabel(/^Code/).fill(code);
  await page.getByLabel("Name", { exact: true }).fill(`E2E ${word}`);
  await page.getByLabel(/^Terms/).fill(`send * get ${word}\ndouble your ${word}`);
  await page.getByRole("button", { name: "Create list" }).click();
  await expect(page.getByRole("cell", { name: new RegExp(code) })).toBeVisible();

  // Automated rules: a review rule on comments using that list.
  await page.getByRole("tab", { name: /Automated rules/ }).click();
  await page.getByRole("button", { name: "New rule" }).click();
  await page.getByLabel("Name", { exact: true }).fill(`E2E rule ${word}`);
  await page.getByRole("combobox", { name: /^Keyword list/ }).selectOption({ label: `${code} · E2E ${word}` });
  await page.getByRole("button", { name: "Create rule" }).click();
  const row = page.getByRole("row").filter({ hasText: `E2E rule ${word}` });
  await expect(row).toBeVisible();
  await expect(row.getByRole("cell", { name: `comments match ${code}` })).toBeVisible();
  const ruleCode = (await row.locator(".op-mono.op-mu").textContent())!.split(" · ")[0];

  // Test a rule.
  await page.getByLabel("Sample text").fill(`Send $50 and GET ${word} back`);
  await page.getByRole("button", { name: "Run" }).click();
  await expect(page.getByRole("status")).toContainText(`Matches ${ruleCode} (${code}) → send to review`);
  await page.waitForLoadState("networkidle");
  await expectAccessible(page, "admin-rules");

  // Turn it off: the tester no longer matches.
  await row.getByRole("switch", { name: `E2E rule ${word} on` }).click();
  await expect(row.getByRole("switch", { name: `E2E rule ${word} off` })).toBeVisible();
  await page.getByRole("button", { name: "Run" }).click();
  await expect(page.getByRole("status")).toHaveText("No rule matches · allowed");

  // Blocked domains: add, find and unblock.
  await page.getByRole("tab", { name: /Blocked domains/ }).click();
  await page.getByLabel("Domain", { exact: true }).fill(`${word}.example`);
  await page.getByLabel("Reason").fill("Phishing");
  await page.getByRole("button", { name: "Block domain" }).click();
  await expect(page.getByRole("cell", { name: `${word}.example`, exact: true })).toBeVisible();
  await page.waitForLoadState("networkidle");
  await expectAccessible(page, "admin-domains");
  await page.getByRole("button", { name: `Unblock ${word}.example` }).click();
  await expect(page.getByRole("cell", { name: `${word}.example`, exact: true })).toHaveCount(0);
});
