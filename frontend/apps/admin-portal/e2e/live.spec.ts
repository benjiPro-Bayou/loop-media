import { expect, test } from "@playwright/test";
import { expectAccessible } from "../../web-client/e2e/a11y";
import { devPassword, resetOtp, staffSignIn, startEncoder, stopEncoder } from "../../web-client/e2e/stack";

const API = process.env.LOOP_API_URL ?? "http://localhost:8080";

/** The creator goes LIVE: a stream key from core-api, then the test encoder publishes with it. */
async function goLive(title: string): Promise<string> {
  const r = await fetch(`${API}/auth/realms/loop/protocol/openid-connect/token`, {
    method: "POST",
    body: new URLSearchParams({ grant_type: "password", client_id: "loop-dev-cli", username: "creator", password: devPassword("creator") }),
  });
  const token = ((await r.json()) as { access_token: string }).access_token;
  const h = { Authorization: `Bearer ${token}`, "Content-Type": "application/json" };
  const res = await fetch(`${API}/v1/live/streams`, {
    method: "POST",
    headers: { ...h, "Idempotency-Key": crypto.randomUUID() },
    body: JSON.stringify({ title, topic: "e2e" }),
  });
  if (!res.ok) throw new Error(`create stream: ${res.status} ${await res.text()}`);
  const setup = (await res.json()) as { stream: { id: string }; stream_key: string };
  startEncoder(setup.stream_key);
  for (let i = 0; i < 30; i++) {
    const s = (await (await fetch(`${API}/v1/live/streams/${setup.stream.id}`, { headers: h })).json()) as { status: string };
    if (s.status === "live") return setup.stream.id;
    await new Promise((ok) => setTimeout(ok, 1000));
  }
  throw new Error("the stream did not go live");
}

test.afterEach(() => stopEncoder());

test("moderator watches a LIVE stream in the monitor and ends it", async ({ page }) => {
  const title = `e2e live ${Date.now()}`;
  await goLive(title);
  resetOtp("staff");
  await page.goto("/");
  await staffSignIn(page, "staff");
  await page.getByRole("link", { name: "LIVE monitor" }).click();
  await expect(page.getByRole("heading", { name: "LIVE monitor" })).toBeVisible();
  const tile = page.getByRole("listitem").filter({ hasText: title });
  await expect(tile).toBeVisible();
  await page.waitForLoadState("networkidle");
  await expectAccessible(page, "admin-live");

  // Watch plays the LL-HLS stream through the gateway.
  await tile.getByRole("button", { name: "Watch" }).click();
  const video = tile.locator("video");
  await expect.poll(() => video.evaluate((v: HTMLVideoElement) => v.readyState), { timeout: 30_000 }).toBeGreaterThanOrEqual(2);

  // End needs a reason; the stream leaves the grid and shows under moderator stops.
  await tile.getByRole("button", { name: "End", exact: true }).click();
  await tile.getByLabel(/^Reason/).fill("Dangerous activity (e2e)");
  await tile.getByRole("button", { name: "End stream" }).click();
  await expect(page.getByRole("listitem").filter({ hasText: title }).filter({ has: page.getByRole("button", { name: "Watch" }) })).toHaveCount(0);
  await expect(page.getByRole("complementary").getByText("Dangerous activity (e2e)")).toBeVisible();
});
