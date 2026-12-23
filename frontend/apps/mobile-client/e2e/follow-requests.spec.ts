import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import { devPassword } from "../../web-client/e2e/stack";

// Asking to follow a private account on the phone app, and answering
// (ADR 0063), as the sample creators maya.okafor and leo.martins.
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

/** Leo's account private or not. */
async function setPrivate(on: boolean) {
  const { settings } = await api<{ settings: { privacy: object } }>("leo.martins", "GET", "/settings");
  await api("leo.martins", "PUT", "/settings", { ...settings, privacy: { ...settings.privacy, private_account: on } });
}

test("Follow asks a private account first and can be withdrawn", async ({ page }) => {
  const leoId = (await api<{ id: string }>("leo.martins", "GET", "/users/me")).id;
  await api("maya.okafor", "DELETE", `/users/${leoId}/follow`);
  await setPrivate(true);
  try {
    await signIn(page, "maya.okafor");
    await go(page, `/u/${leoId}`);
    await page.getByRole("button", { name: "Follow", exact: true }).last().click();
    const requested = page.getByRole("button", { name: /^Requested/ });
    await expect(requested).toBeVisible();
    await expect(page.getByText("You asked to follow it.")).toBeVisible();
    await expect.poll(async () => (await api<{ viewer_requested: boolean }>("maya.okafor", "GET", `/users/${leoId}`)).viewer_requested).toBe(true);
    await requested.click();
    await expect(requested).toHaveCount(0);
    await expect.poll(async () => (await api<{ viewer_requested: boolean }>("maya.okafor", "GET", `/users/${leoId}`)).viewer_requested).toBe(false);
  } finally {
    await setPrivate(false);
    await api("maya.okafor", "PUT", `/users/${leoId}/follow`);
  }
});

test("a private account accepts a request, then removes the follower", async ({ page }) => {
  const mayaId = (await api<{ id: string }>("maya.okafor", "GET", "/users/me")).id;
  const leoId = (await api<{ id: string }>("leo.martins", "GET", "/users/me")).id;
  const follows = async () => (await api<{ viewer_follows: boolean }>("maya.okafor", "GET", `/users/${leoId}`)).viewer_follows;
  await api("leo.martins", "PUT", `/users/${mayaId}/follow`); // so accepting makes them friends
  await api("maya.okafor", "DELETE", `/users/${leoId}/follow`);
  await setPrivate(true);
  try {
    await api("maya.okafor", "PUT", `/users/${leoId}/follow`);
    await signIn(page, "leo.martins");
    await go(page, "/settings/privacy");
    await page.getByRole("button", { name: /^Follow requests/ }).click();
    await page.getByRole("button", { name: "Accept @maya.okafor" }).click();
    await expect(page.getByRole("button", { name: "Friends" })).toBeVisible();
    await expect.poll(follows).toBe(true);
    await go(page, `/people/${leoId}?list=followers`);
    await page.getByRole("button", { name: "Remove follower @maya.okafor" }).click();
    await expect(page.getByText("@maya.okafor").filter({ visible: true })).toHaveCount(0);
    await expect.poll(follows).toBe(false);
  } finally {
    await setPrivate(false);
    await api("maya.okafor", "PUT", `/users/${leoId}/follow`);
    await api("leo.martins", "PUT", `/users/${mayaId}/follow`);
  }
});
