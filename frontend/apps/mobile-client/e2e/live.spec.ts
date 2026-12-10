import { expect, test, type Page } from "@playwright/test";
import { devPassword, startEncoder, stopEncoder } from "../../web-client/e2e/stack";

async function signIn(page: Page) {
  await page.goto("/");
  await expect(page.getByText("Short videos from people worth watching.")).toBeVisible();
  const [popup] = await Promise.all([page.waitForEvent("popup"), page.getByRole("button", { name: "Log in" }).click()]);
  const form = await popup.locator("#username").waitFor({ timeout: 10_000 }).then(() => true, () => false);
  if (form) {
    await popup.locator("#username").fill("creator");
    await popup.locator("#password").fill(devPassword("creator"));
    await popup.locator("#kc-login").click();
  }
  await expect(page.getByRole("tab", { name: "For You" })).toBeVisible();
}

/** In-app navigation: a reload would sign in again (tokens live in memory only). */
async function go(page: Page, to: string) {
  await page.evaluate((path) => {
    window.history.pushState({}, "", path);
    window.dispatchEvent(new PopStateEvent("popstate"));
  }, to);
}

test.afterEach(() => stopEncoder());

test("creator goes LIVE with an encoder, a viewer watches and chats, and the creator ends it", async ({ page, context }) => {
  await signIn(page);

  // G1 Go LIVE: setup, then the encoder settings.
  await go(page, "/go-live");
  const title = `mobile live ${Date.now()}`;
  await page.getByLabel("LIVE title").fill(title);
  const [created] = await Promise.all([
    page.waitForResponse((r) => r.url().endsWith("/v1/live/streams") && r.request().method() === "POST"),
    page.getByRole("button", { name: "Go LIVE" }).click(),
  ]);
  const setup = (await created.json()) as { stream: { id: string }; stream_key: string; ingest_url: string };
  await expect(page.getByText("Waiting for your encoder…", { exact: false })).toBeVisible();
  await expect(page.getByText(setup.ingest_url)).toBeVisible();
  await expect(page.getByText(setup.stream_key)).toHaveCount(0); // hidden until asked
  await page.getByRole("button", { name: "Show stream key" }).click();
  await expect(page.getByText(setup.stream_key)).toBeVisible();

  startEncoder(setup.stream_key);
  await expect(page.getByText("You’re LIVE.", { exact: false })).toBeVisible({ timeout: 30_000 });

  // 18 LIVE: the same account in a second tab watches (the stream plays) and chats.
  const viewer = await context.newPage();
  await signIn(viewer);
  await go(viewer, `/live/${setup.stream.id}`);
  await expect(viewer.getByText(title)).toBeVisible();
  await expect.poll(() => viewer.locator("video").evaluate((v: HTMLVideoElement) => v.readyState), { timeout: 30_000 }).toBeGreaterThanOrEqual(2);
  const line = `hello from e2e ${Date.now()}`;
  await viewer.getByLabel("Say something").fill(line);
  await viewer.getByRole("button", { name: "Send", exact: true }).click();
  await expect(viewer.getByText(line)).toBeVisible();

  // The creator ends it; the viewer's room says so on its next poll.
  await page.getByRole("button", { name: "End LIVE" }).click();
  await expect(page.getByText("LIVE ended")).toBeVisible();
  await expect(viewer.getByText("LIVE HAS ENDED")).toBeVisible({ timeout: 20_000 });
});
