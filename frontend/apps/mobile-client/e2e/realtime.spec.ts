import { expect, test, type Page } from "@playwright/test";
import { devPassword, seedFollow, userIdByHandle } from "../../web-client/e2e/stack";

// Live events (ADR 0032): the open app hears about new activity over the
// event stream and re-reads at once. While the stream is up the fallback
// poll runs once a minute, so a re-read within seconds proves the stream.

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

test("a new notification reaches the open activity screen over the live stream", async ({ page }) => {
  const stream = page.waitForResponse((r) => r.url().endsWith("/v1/events") && r.status() === 200);
  await signIn(page);
  await stream;

  await page.getByRole("navigation", { name: "Main" }).getByRole("button", { name: "Inbox" }).click();
  await page.getByRole("button", { name: /^Activity/ }).click();
  await expect(page.getByRole("button", { name: "Notification settings" })).toBeVisible();
  await page.waitForTimeout(1500); // the screen's first read is done

  const creator = userIdByHandle("creator");
  expect(creator).toBeTruthy();
  let id = "";
  const reread = page.waitForResponse(
    async (r) => {
      if (!/\/v1\/notifications(\?|$)/.test(r.url()) || r.request().method() !== "GET") return false;
      const body = (await r.json().catch(() => ({ items: [] }))) as { items: { id: string }[] };
      return id !== "" && body.items.some((n) => n.id === id);
    },
    { timeout: 8_000 },
  );
  id = seedFollow(creator!);
  await reread;
});
