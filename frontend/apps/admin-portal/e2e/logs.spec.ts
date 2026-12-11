import { expect, test } from "@playwright/test";
import { expectAccessible } from "../../web-client/e2e/a11y";
import { resetOtp, staffSignIn } from "../../web-client/e2e/stack";

test("admin searches service logs and opens a line", async ({ page }) => {
  resetOtp("admin");
  await page.goto("/");
  await staffSignIn(page, "admin");
  await page.getByRole("link", { name: "Logs" }).click();
  await expect(page.getByRole("heading", { name: "Logs" })).toBeVisible();

  // Alloy ships every compose container's output; the gateway logs each request.
  await page.getByRole("checkbox", { name: "gateway" }).check();
  await page.getByLabel("Time range").selectOption("1h");
  await page.getByRole("button", { name: "Run", exact: true }).click();
  await expect(page.getByRole("status")).toHaveText(/^[1-9][\d,]* of [\d,]+ events$/, { timeout: 15_000 });
  const first = page.getByRole("region", { name: "Log lines" }).getByRole("row").nth(1);
  await expect(first.getByRole("cell").nth(2)).toHaveText("gateway");
  await first.getByRole("button").click();
  await expect(page.locator(".ad-raw")).toBeVisible();
  await page.waitForLoadState("networkidle");
  await expectAccessible(page, "admin-logs");

  // A filter nothing matches.
  await page.getByLabel("Contains").fill(`no-such-line-${Date.now()}`);
  await page.getByRole("button", { name: "Run", exact: true }).click();
  await expect(page.getByText("No log lines match.")).toBeVisible();
  await expect(page.getByRole("status")).toHaveText("0 of 0 events");
});
