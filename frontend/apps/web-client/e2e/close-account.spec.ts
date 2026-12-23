import { randomUUID } from "node:crypto";
import { readFile } from "node:fs/promises";
import { expect, test, type Browser, type Page } from "@playwright/test";
import { expectAccessible } from "./a11y";
import { devPassword } from "./stack";

// Closing an account and downloading its data (ADR 0066), as the sample
// creator leo.martins (seed.sh). Everything is undone at the end.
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

async function openAs(browser: Browser, user: User, path: string): Promise<Page> {
  const page = await (await browser.newContext()).newPage();
  await page.goto(path);
  await page.locator("#username").fill(user);
  await page.locator("#password").fill(devPassword("creator"));
  await page.locator("#kc-login").click();
  return page;
}

test("download your data, deactivate, come back, delete and change your mind", async ({ browser }) => {
  const { id } = await api<{ id: string }>("leo.martins", "GET", "/users/me");
  await api("leo.martins", "DELETE", "/users/me/closure");
  const page = await openAs(browser, "leo.martins", "/settings");
  const [file] = await Promise.all([page.waitForEvent("download"), page.getByRole("button", { name: "Download", exact: true }).click()]);
  const data = JSON.parse(await readFile(await file.path(), "utf8")) as { account: { profile: { id: string } } };
  expect(data.account.profile.id).toBe(id);

  await page.getByRole("link", { name: "Deactivate", exact: true }).click();
  await page.getByRole("button", { name: "Deactivate", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Your account is deactivated" })).toBeVisible();
  await expectAccessible(page, "web-closed-account");
  await expect(api("maya.okafor", "GET", `/users/${id}`)).rejects.toThrow("404");
  // Still closed on the next visit, until they say so.
  await page.reload();
  await page.getByRole("button", { name: "Bring my account back" }).click();
  await expect(page.getByRole("heading", { name: "Delete account" }).or(page.getByRole("heading", { name: "Deactivate account" }))).toBeVisible();
  await api("maya.okafor", "GET", `/users/${id}`);

  await page.goto("/settings");
  await page.getByRole("link", { name: "Delete account" }).click();
  const button = page.getByRole("button", { name: "Delete my account" });
  await expect(button).toBeDisabled();
  await expectAccessible(page, "web-delete-account");
  await page.getByLabel(/^Type your username/).fill((await api<{ handle: string }>("leo.martins", "GET", "/users/me")).handle);
  await button.click();
  await expect(page.getByRole("heading", { name: "Your account is being deleted" })).toBeVisible();
  await page.getByRole("button", { name: "Keep my account" }).click();
  await expect(button).toBeVisible();
  await api("maya.okafor", "GET", `/users/${id}`);
});
