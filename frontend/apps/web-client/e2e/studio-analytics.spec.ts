import { expect, test } from "@playwright/test";
import { expectAccessible } from "./a11y";
import { devPassword, seedView } from "./stack";

const API = process.env.LOOP_API_URL ?? "http://localhost:8080";

/** The creator's token (development password grant, as the smoke test uses). */
async function token(): Promise<string> {
  const r = await fetch(`${API}/auth/realms/loop/protocol/openid-connect/token`, {
    method: "POST",
    body: new URLSearchParams({ grant_type: "password", client_id: "loop-dev-cli", username: "creator", password: devPassword("creator") }),
  });
  return ((await r.json()) as { access_token: string }).access_token;
}

test("creator reads WG7 Studio analytics, and the player reports watch time", async ({ page }) => {
  const me = (await (await fetch(`${API}/v1/users/me`, { headers: { Authorization: `Bearer ${await token()}` } })).json()) as { id: string };
  // Runs after critical.spec, which publishes a video for the creator.
  const videoId = seedView(me.id);
  expect(videoId, "the creator needs a published video").not.toBeNull();

  await page.goto("/");
  await page.locator("#username").fill("creator");
  await page.locator("#password").fill(devPassword("creator"));
  await page.locator("#kc-login").click();
  await expect(page.getByRole("tab", { name: "For You" })).toBeVisible();

  // Leaving a video reports a view with the time it was on screen (the
  // server skips the creator's own views, but still answers 204). The web
  // client keeps tokens in memory, so navigate inside the app.
  await expect(page.locator("video").first()).toBeVisible();
  await page.waitForTimeout(1500);
  const report = page.waitForRequest((r) => r.method() === "POST" && /\/v1\/videos\/[0-9a-f-]{36}\/views$/.test(r.url()));
  await page.getByRole("link", { name: "Analytics" }).click();
  const body = (await report).postDataJSON() as { source: string; watched_ms: number };
  expect(body.source).toBe("feed");
  expect(body.watched_ms).toBeGreaterThanOrEqual(1000);

  await expect(page.getByRole("heading", { name: "Analytics" })).toBeVisible();
  for (const k of ["Video views", "Profile views", "Likes", "Comments", "New followers"]) await expect(page.getByText(k, { exact: true }).first()).toBeVisible();
  await expect(page.getByText("Video views · daily")).toBeVisible();
  await expect(page.getByText("For You feed")).toBeVisible();
  await expect(page.locator(`a[href="/v/${videoId}"]`).first()).toBeVisible();
  await expectAccessible(page, "web-studio-analytics");

  await page.getByLabel("Date range").selectOption("7");
  await page.getByRole("tab", { name: "Content" }).click();
  await expect(page.getByText("Average watch time")).toBeVisible();
  await page.getByRole("tab", { name: "Followers" }).click();
  await expect(page.getByText("New followers · daily")).toBeVisible();
  await page.getByRole("tab", { name: "LIVE" }).click();
  await expect(page.getByRole("tabpanel")).toBeVisible();
});
