import { randomUUID } from "node:crypto";
import { expect, test, type Browser, type Page } from "@playwright/test";
import { expectAccessible } from "./a11y";
import { devPassword } from "./stack";

// Asking to follow a private account and being let in (ADR 0063):
// maya.okafor asks leo.martins, two sample creators (seed.sh).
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

/** Leo's account private or not. */
async function setPrivate(on: boolean) {
  const { settings } = await api<{ settings: { privacy: object } }>("leo.martins", "GET", "/settings");
  await api("leo.martins", "PUT", "/settings", { ...settings, privacy: { ...settings.privacy, private_account: on } });
}

test("a private account accepts, and later removes, a follower", async ({ browser }) => {
  test.setTimeout(120_000);
  const mayaId = (await api<{ id: string }>("maya.okafor", "GET", "/users/me")).id;
  const leoId = (await api<{ id: string }>("leo.martins", "GET", "/users/me")).id;
  await api("maya.okafor", "DELETE", `/users/${leoId}/follow`);
  await setPrivate(true);
  try {
    const maya = await openAs(browser, "maya.okafor", `/u/${leoId}`);
    await maya.getByRole("button", { name: "Follow", exact: true }).click();
    await expect(maya.getByRole("button", { name: "Requested" })).toBeVisible();
    await expect(maya.getByText("You asked to follow it.")).toBeVisible();

    const leo = await openAs(browser, "leo.martins", "/inbox");
    await leo.getByRole("link", { name: "asked to follow you." }).first().click();
    await expect(leo.getByRole("button", { name: "Accept @maya.okafor" })).toBeVisible();
    await expectAccessible(leo, "web-follow-requests");
    await leo.getByRole("button", { name: "Accept @maya.okafor" }).click();
    await expect(leo.getByText("Accepted")).toBeVisible();

    await maya.reload();
    await expect(maya.getByRole("button", { name: "Following" })).toBeVisible();
    await expect(maya.getByText("This account is private.")).toHaveCount(0);

    await leo.goto(`/u/${leoId}/people?list=followers`);
    await leo.getByRole("button", { name: "Remove follower @maya.okafor" }).click();
    await expect(leo.getByText("Removed")).toBeVisible();
    await maya.reload();
    await expect(maya.getByText("This account is private.")).toBeVisible();
  } finally {
    // Put the sample data back.
    await setPrivate(false);
    await api("maya.okafor", "PUT", `/users/${leoId}/follow`);
    await api("leo.martins", "PUT", `/users/${mayaId}/follow`);
  }
});
