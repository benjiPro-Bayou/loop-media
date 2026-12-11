import { expect, test } from "@playwright/test";
import { expectAccessible } from "../../web-client/e2e/a11y";
import { resetOtp, seedDeadLetter, staffSignIn } from "../../web-client/e2e/stack";

test("admin replays and dismisses dead letters", async ({ page }) => {
  const first = seedDeadLetter();
  const second = seedDeadLetter();
  resetOtp("admin");
  await page.goto("/");
  await staffSignIn(page, "admin");
  await page.getByRole("link", { name: "Dead letters" }).click();
  await expect(page.getByRole("heading", { name: "Dead letters" })).toBeVisible();

  const table = page.getByRole("region", { name: "Dead letters" });
  const row = (subject: string) => table.getByRole("row").filter({ hasText: subject });
  await expect(row(first)).toContainText("notifications");
  await expect(row(first)).toContainText("e2e: simulated outage");
  await row(first).getByText(first).click();
  await expect(row(first).getByLabel("Event body")).toContainText('"e2e": true');
  await page.waitForLoadState("networkidle");
  await expectAccessible(page, "admin-dead-letters");

  await page.getByRole("button", { name: `Replay ${first} to notifications` }).click();
  await expect(page.getByRole("status")).toHaveText(`Replayed ${first} to notifications. If it fails again it comes back here.`);
  await expect(row(first)).toHaveCount(0);

  await page.getByRole("button", { name: `Dismiss ${second} for notifications` }).click();
  await expect(page.getByRole("status")).toHaveText(`Dismissed ${second} for notifications.`);
  await expect(row(second)).toHaveCount(0);

  await page.getByLabel("Status").selectOption("replayed");
  await page.getByRole("button", { name: "Apply" }).click();
  await expect(row(first).getByText("Replayed", { exact: true })).toBeVisible();
});
