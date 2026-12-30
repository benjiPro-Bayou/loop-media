import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import { devPassword } from "../../web-client/e2e/stack";

// The profile photo and the username field on the phone app (ADR 0064), as
// the sample creator leo.martins. His username itself stays: it can change
// only once every 30 days.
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

/** A 600 x 400 picture, made in the page. */
async function picture(page: Page) {
  const url = await page.evaluate(() => {
    const c = document.createElement("canvas");
    c.width = 600;
    c.height = 400;
    const g = c.getContext("2d")!;
    g.fillStyle = "#c33";
    g.fillRect(0, 0, 600, 400);
    return c.toDataURL("image/png");
  });
  return { name: "me.png", mimeType: "image/png", buffer: Buffer.from(url.split(",")[1]!, "base64") };
}

test("add and remove a profile photo; a taken username is refused", async ({ page }) => {
  const { id } = await api<{ id: string }>("leo.martins", "GET", "/users/me");
  const photo = async () => (await api<{ photo_url?: string }>("maya.okafor", "GET", `/users/${id}`)).photo_url;
  await api("leo.martins", "DELETE", "/users/me/photo");
  await signIn(page, "leo.martins");
  await go(page, "/me");
  await page.getByRole("button", { name: "Edit profile" }).click();
  const [chooser] = await Promise.all([page.waitForEvent("filechooser"), page.getByRole("button", { name: "Add photo" }).click()]);
  await chooser.setFiles(await picture(page));
  await expect(page.getByRole("button", { name: "Change photo" })).toBeVisible();
  expect(await photo()).toContain(`/media/profiles/${id}/`);

  await page.getByLabel("Username").fill("maya.okafor");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByText("this username is taken")).toBeVisible();
  await page.getByRole("button", { name: "Remove photo" }).click();
  await expect(page.getByRole("button", { name: "Add photo" })).toBeVisible();
  expect(await photo()).toBeUndefined();
});
