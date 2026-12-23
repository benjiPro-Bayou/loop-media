import { randomUUID } from "node:crypto";
import { expect, test, type Browser, type Page } from "@playwright/test";
import { expectAccessible } from "./a11y";
import { devPassword } from "./stack";

// The profile photo, and the username field (ADR 0064), as the sample
// creator leo.martins (seed.sh). His username itself stays: it can change
// only once every 30 days.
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

test("add, see and remove a profile photo; a taken username is refused", async ({ browser }) => {
  const { id } = await api<{ id: string }>("leo.martins", "GET", "/users/me");
  const photo = async () => (await api<{ photo_url?: string }>("maya.okafor", "GET", `/users/${id}`)).photo_url;
  await api("leo.martins", "DELETE", "/users/me/photo");
  const page = await openAs(browser, "leo.martins", `/u/${id}`);
  await page.getByRole("button", { name: "Edit profile" }).click();
  await expectAccessible(page, "web-edit-profile");
  await page.getByLabel("Photo file").setInputFiles(await picture(page));
  await expect(page.getByRole("button", { name: "Change photo" })).toBeVisible();
  const url = await photo();
  expect(url).toContain(`/media/profiles/${id}/`);
  // Served by the gateway, and shown in the page's header too.
  const file = await fetch(url!);
  expect([file.status, file.headers.get("content-type")]).toEqual([200, "image/jpeg"]);
  const shown = page.locator(`.web-me img[src="${url}"]`);
  await expect.poll(() => shown.evaluate((i: HTMLImageElement) => i.naturalWidth)).toBe(400);

  await page.getByLabel("Username").fill("maya.okafor");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByText("this username is taken")).toBeVisible();

  await page.getByRole("button", { name: "Remove photo" }).click();
  await expect(page.getByRole("button", { name: "Add photo" })).toBeVisible();
  expect(await photo()).toBeUndefined();
  expect((await fetch(url!)).status).not.toBe(200);
});
