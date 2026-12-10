import { expect, test, type Page } from "@playwright/test";
import { expectAccessible } from "./a11y";
import { devPassword, startEncoder, stopEncoder } from "./stack";

const API = process.env.LOOP_API_URL ?? "http://localhost:8080";

async function signIn(page: Page) {
  await page.goto("/");
  await page.locator("#username").fill("creator");
  await page.locator("#password").fill(devPassword("creator"));
  await page.locator("#kc-login").click();
  await expect(page.getByRole("tab", { name: "For You" })).toBeVisible();
}

/** The creator's token (development password grant, as the smoke test uses). */
async function token(): Promise<string> {
  const r = await fetch(`${API}/auth/realms/loop/protocol/openid-connect/token`, {
    method: "POST",
    body: new URLSearchParams({ grant_type: "password", client_id: "loop-dev-cli", username: "creator", password: devPassword("creator") }),
  });
  return ((await r.json()) as { access_token: string }).access_token;
}

test.afterEach(() => stopEncoder());

test("viewer finds a LIVE stream, watches it, chats, and sees it end", async ({ page }) => {
  const h = { Authorization: `Bearer ${await token()}`, "Content-Type": "application/json" };
  const title = `web live ${Date.now()}`;
  const res = await fetch(`${API}/v1/live/streams`, { method: "POST", headers: { ...h, "Idempotency-Key": crypto.randomUUID() }, body: JSON.stringify({ title }) });
  expect(res.status).toBe(201);
  const setup = (await res.json()) as { stream: { id: string }; stream_key: string };
  startEncoder(setup.stream_key);

  await signIn(page);
  await page.getByRole("link", { name: "LIVE" }).click();
  await expect(page.getByRole("heading", { name: "LIVE now" })).toBeVisible();
  await page.getByRole("link", { name: new RegExp(title) }).click({ timeout: 30_000 });

  // W7 LIVE: the LL-HLS stream plays through the gateway (CSP and CORS allow it).
  await expect(page.getByText(title)).toBeVisible();
  await expect.poll(() => page.locator("video").evaluate((v: HTMLVideoElement) => v.currentTime), { timeout: 30_000 }).toBeGreaterThan(1);
  const line = `hi from the web ${Date.now()}`;
  await page.getByLabel("Say something nice").fill(line);
  await page.getByRole("button", { name: "Send" }).click();
  await expect(page.getByRole("list").getByText(line)).toBeVisible();
  await expectAccessible(page, "web-live");

  await fetch(`${API}/v1/live/streams/${setup.stream.id}/end`, { method: "POST", headers: h });
  await expect(page.getByText("This LIVE has ended.")).toBeVisible({ timeout: 20_000 });
});
