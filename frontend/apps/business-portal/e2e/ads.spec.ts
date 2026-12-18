import { expect, test } from "@playwright/test";
import { expectAccessible } from "../../web-client/e2e/a11y";
import { devPassword, resetOtp, seedTopUp, staffSignIn } from "../../web-client/e2e/stack";

const API = process.env.LOOP_API_URL ?? "http://localhost:8080";

/** In-app navigation: a reload would sign in again (tokens live in memory only). */
async function go(page: import("@playwright/test").Page, to: string) {
  await page.evaluate((path) => {
    window.history.pushState({}, "", path);
    window.dispatchEvent(new PopStateEvent("popstate"));
  }, to);
}

/** A published video from the feed (infra/compose/seed.sh publishes some) and the account that posted it. */
async function promotableVideo(): Promise<{ account: string; video: string }> {
  const r = await fetch(`${API}/auth/realms/loop/protocol/openid-connect/token`, {
    method: "POST",
    body: new URLSearchParams({ grant_type: "password", client_id: "loop-dev-cli", username: "creator", password: devPassword("creator") }),
  });
  if (!r.ok) throw new Error(`creator sign-in: ${r.status}`);
  const token = ((await r.json()) as { access_token: string }).access_token;
  const feed = (await (await fetch(`${API}/v1/feed?limit=50`, { headers: { Authorization: `Bearer ${token}` } })).json()) as {
    items: { id: string; creator_id: string }[];
  };
  const v = feed.items[0];
  if (!v) throw new Error("no published video: run infra/compose/seed.sh");
  return { account: v.creator_id, video: v.id };
}

test("ads ops registers and verifies an advertiser, then a campaign goes from review to approved and paused", async ({ page }) => {
  const { account, video } = await promotableVideo();
  const brand = `Northwind ${Date.now()}`;
  const campaign = `Winter launch ${Date.now()}`;

  resetOtp("staff");
  await page.goto("/");
  await staffSignIn(page, "staff");
  await expect(page.getByRole("heading", { name: "Ads operations" })).toBeVisible();
  await page.waitForLoadState("networkidle");
  await expectAccessible(page, "ads-review");

  // Register the video's account as an advertiser (a re-run finds it already registered).
  await go(page, "/advertisers");
  const row = page.locator(`tr[data-account="${account}"]`);
  await page.waitForLoadState("networkidle");
  if ((await row.count()) === 0) {
    await page.getByRole("button", { name: "Register advertiser" }).click();
    const form = page.getByRole("form", { name: "Register advertiser" });
    await form.getByLabel("Business name").fill(brand);
    await form.getByLabel("Category").selectOption("food");
    await form.getByLabel(/^Country/).fill("US");
    await form.getByLabel(/^Loop account ID/).fill(account);
    await form.getByRole("button", { name: "Register" }).click();
  }
  await expect(row).toBeVisible();
  if (await row.getByRole("button", { name: /^Verify / }).count()) {
    await row.getByRole("button", { name: /^Verify / }).click();
    await page.getByLabel(/What was checked/).fill("Registration checked (e2e).");
    await page.getByRole("button", { name: "Confirm verified" }).click();
  }
  await expect(row.getByText("Verified", { exact: true })).toBeVisible();
  // Approval reserves the budget from prepaid money, which finance records (ADR 0019).
  seedTopUp(account, "USD", 250_000);
  await row.getByRole("button", { name: /^Money for / }).click();
  await expect(page.getByRole("region", { name: /^Billing for / }).first()).toContainText("Prepaid");
  await page.waitForLoadState("networkidle");
  await expectAccessible(page, "ads-advertisers");

  // Submit a campaign promoting that video.
  const advertiser = (await row.locator("td").first().innerText()).trim();
  await go(page, "/campaigns");
  await page.getByRole("button", { name: "New campaign" }).click();
  const form = page.getByRole("form", { name: "New campaign" });
  await form.getByLabel(/^Advertiser/).selectOption({ label: advertiser });
  await form.getByLabel("Campaign name", { exact: true }).fill(campaign);
  await form.getByLabel(/^Video ID/).fill(video);
  await form.getByLabel(/^Landing page/).fill("https://northwind.example/winter");
  await form.getByLabel(/^Countries/).fill("us, ca");
  await form.getByLabel("Budget", { exact: true }).fill("2500");
  await form.getByLabel("Ends", { exact: true }).fill("2030-01-31");
  await form.getByRole("button", { name: "Submit for review" }).click();
  await expect(page.getByText(`${campaign} submitted for creative review.`)).toBeVisible();

  // Approve it from the creative review queue, with the video playing in the card.
  await go(page, "/");
  const card = page.getByRole("article", { name: `Creative: ${campaign}` });
  await expect(card.getByLabel(`Ad creative for ${campaign}`)).toHaveAttribute("poster", /thumb\.jpg$/);
  await card.getByRole("button", { name: "Approve" }).click();
  await expect(page.getByText(`${campaign}: approved.`)).toBeVisible();

  await go(page, "/campaigns?status=approved");
  await page.getByRole("button", { name: `Pause ${campaign}` }).click();
  await expect(page.getByText(`${campaign}: paused.`)).toBeVisible();
  await page.waitForLoadState("networkidle");
  await expectAccessible(page, "ads-campaigns");
});

test("users without the ads role get self-service, not ads operations", async ({ page }) => {
  // Since ADR 0044 any account may advertise; only ads ops see the
  // operations pages (self-service.spec.ts covers applying).
  resetOtp("finance");
  await page.goto("/");
  await staffSignIn(page, "finance");
  await expect(page.getByRole("form", { name: "Advertise your business on Loop" }).or(page.getByText("Business verification"))).toBeVisible();
  await expect(page.getByRole("link", { name: "Creative review" })).toHaveCount(0);
});
