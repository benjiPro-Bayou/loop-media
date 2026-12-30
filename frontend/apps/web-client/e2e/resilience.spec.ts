import { expect, test, type Page } from "@playwright/test";
import { devPassword } from "./stack";

// The web app when the server is busy or restarting: it never floods the
// server, and it recovers without a reload.
async function signIn(page: Page, path: string) {
  await page.goto(path);
  await page.locator("#username").fill("creator");
  await page.locator("#password").fill(devPassword("creator"));
  await page.locator("#kc-login").click();
}

test("a feed that fails is asked for again only on Try again", async ({ page }) => {
  let asked = 0;
  let down = true;
  await page.route(/\/v1\/feed/, (route) => {
    asked++;
    return down ? route.fulfill({ status: 500, contentType: "application/problem+json", headers: { "Access-Control-Allow-Origin": "*" }, body: '{"title":"Down","status":500}' }) : route.continue();
  });
  await signIn(page, "/");
  await expect(page.getByText("Could not load the feed")).toBeVisible();
  await page.waitForTimeout(1500);
  expect(asked).toBe(1);
  down = false;
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(page.getByRole("article")).toBeVisible();
});

test("sign-in recovers from a failed answer, and opens the page asked for without loading the feed", async ({ page }) => {
  let failures = 1;
  let feed = 0;
  await page.route(/openid-connect\/token/, (route) => (failures-- > 0 ? route.abort() : route.continue()));
  await page.route(/\/v1\/feed/, (route) => (feed++, route.continue()));
  await signIn(page, "/settings");
  await expect(page.getByRole("heading", { name: "Settings" })).toBeVisible();
  await expect(page).toHaveURL(/\/settings$/);
  expect(feed).toBe(0);

  // Twice in a row: the app says so and offers another try.
  failures = 2;
  await page.goto("/settings");
  await expect(page.getByText("Couldn’t sign you in")).toBeVisible();
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(page.getByRole("heading", { name: "Settings" })).toBeVisible();
});
