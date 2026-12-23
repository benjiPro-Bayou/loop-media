import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import { devPassword } from "../../web-client/e2e/stack";

// Closing an account and downloading its data on the phone app (ADR 0066),
// as the sample creator leo.martins. Everything is undone at the end.
test.use({ actionTimeout: 15_000 });

const API = process.env.LOOP_API_URL ?? "http://localhost:8080";
type User = "maya.okafor" | "leo.martins";

async function api<T>(user: User, method: string, path: string, body?: unknown): Promise<T> {
  const t = await fetch(`${API}/auth/realms/loop/protocol/openid-connect/token`, {
    method: "POST",
    body: new URLSearchParams({ grant_type: "password", client_id: "loop-dev-cli", username: user, password: devPassword("creator") }),
  });
  const { access_token } = (await t.json()) as { access_token: string };
  const r = await fetch(`${API}/v1${path}`, {
    method,
    headers: { Authorization: `Bearer ${access_token}`, "Content-Type": "application/json", "Idempotency-Key": randomUUID() },
    ...(body ? { body: JSON.stringify(body) } : {}),
  });
  if (!r.ok) throw new Error(`${method} ${path}: ${r.status} ${await r.text()}`);
  return (r.status === 202 || r.status === 204 ? undefined : await r.json()) as T;
}

async function signIn(page: Page, user: string) {
  await page.goto("/");
  const [popup] = await Promise.all([page.waitForEvent("popup"), page.getByRole("button", { name: "Log in" }).click()]);
  await popup.locator("#username").fill(user);
  await popup.locator("#password").fill(devPassword("creator"));
  await popup.locator("#kc-login").click();
  await expect(page.getByRole("tab", { name: "For You" })).toBeVisible();
}

/** Opens a screen without a reload: the web build keeps the session in memory. */
async function go(page: Page, path: string) {
  await page.evaluate((p) => {
    window.history.pushState({}, "", p);
    window.dispatchEvent(new PopStateEvent("popstate"));
  }, path);
}

test("download your data, delete the account and change your mind", async ({ page }) => {
  const { id, handle } = await api<{ id: string; handle: string }>("leo.martins", "GET", "/users/me");
  await api("leo.martins", "DELETE", "/users/me/closure");
  await signIn(page, "leo.martins");
  await go(page, "/settings/account");
  const [file] = await Promise.all([page.waitForEvent("download"), page.getByRole("button", { name: /^Download your data/ }).click()]);
  expect(file.suggestedFilename()).toBe("loop-data.json");
  await expect(page.getByText("Your data was saved")).toBeVisible();

  await page.getByRole("button", { name: /^Delete account/ }).click();
  const button = page.getByRole("button", { name: "Delete my account" });
  await expect(button).toBeDisabled();
  await page.getByLabel("Your username").fill(handle);
  await button.click();
  await expect(page.getByRole("heading", { name: "Your account is being deleted" })).toBeVisible();
  await expect(api("maya.okafor", "GET", `/users/${id}`)).rejects.toThrow("404");
  await page.getByRole("button", { name: "Keep my account" }).click();
  await expect(page.getByRole("heading", { name: "Your account is being deleted" })).toBeHidden();
  await api("maya.okafor", "GET", `/users/${id}`);
});
