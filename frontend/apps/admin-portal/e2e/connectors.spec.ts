import { expect, test } from "@playwright/test";
import { resetOtp, staffSignIn } from "../../web-client/e2e/stack";

test("admin creates a connector and saves a draft version with Vault references only", async ({ page }) => {
  resetOtp("admin");
  await page.goto("/");
  await staffSignIn(page, "admin");
  await expect(page.getByRole("heading", { name: "Connectors" })).toBeVisible();

  const name = `Bank e2e ${Date.now()}`;
  await page.getByRole("button", { name: "New connector" }).click();
  await page.getByLabel("Name").fill(name);
  await page.getByLabel("Kind").selectOption("bank");
  await page.getByRole("button", { name: "Create connector" }).click();
  await expect(page.getByRole("row", { name: new RegExp(name) })).toContainText("None");

  // A raw secret is refused before it leaves the browser.
  await page.getByLabel("Base URL").fill("https://sandbox.bank-e2e.example/api");
  await page.getByLabel("Settings 1 name").fill("timeout_seconds");
  await page.getByLabel("Settings 1 value").fill("20");
  await page.getByLabel("Secret references 1 name").fill("oauth_client");
  await page.getByLabel("Secret references 1 value").fill("plain-secret");
  await page.getByRole("button", { name: "Save draft" }).click();
  await expect(page.getByText("Use a Vault reference: vault:<path>#<key>.")).toBeVisible();

  await page.getByLabel("Secret references 1 value").fill("vault:kv/connectors/bank-e2e#client_secret");
  await page.getByRole("button", { name: "Save draft" }).click();
  await expect(page.getByRole("status")).toContainText("Saved version 1 as a draft.");
  await expect(page.getByRole("row", { name: new RegExp(name) })).toContainText("v1 draft");
});

test("staff without the admin or moderator role cannot use the admin portal", async ({ page }) => {
  resetOtp("finance");
  await page.goto("/");
  await staffSignIn(page, "finance");
  await expect(page.getByRole("alert")).toContainText("This portal needs the admin or moderator role.");
  // The API refuses too: the portal check is for display only.
});

test("strict CSP and runtime config without secrets", async ({ request }) => {
  const res = await request.get("/");
  const csp = res.headers()["content-security-policy"] ?? "";
  expect(csp).toContain("script-src 'self';");
  expect(csp).toContain("frame-ancestors 'none'");
  expect(csp).not.toContain("unsafe-eval");
  const cfg = (await (await request.get("/config.json")).json()) as Record<string, string>;
  expect(Object.keys(cfg).sort()).toEqual(["apiBaseUrl", "oidcAuthority", "oidcClientId"]);
});
