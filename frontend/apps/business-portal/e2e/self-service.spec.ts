import { expect, test } from "@playwright/test";
import { expectAccessible } from "../../web-client/e2e/a11y";
import { resetOtp, staffSignIn } from "../../web-client/e2e/stack";

// Advertiser self-service (ADR 0044): an account without the ads role
// signs in with MFA, applies to advertise and sees its business.
test("an account without the ads role applies to advertise and sees its business", async ({ page }) => {
  resetOtp("admin");
  await page.goto("/");
  await staffSignIn(page, "admin");
  const apply = page.getByRole("form", { name: "Advertise your business on Loop" });
  const verification = page.getByText("Business verification");
  await expect(apply.or(verification)).toBeVisible();
  if (await apply.isVisible()) {
    await apply.getByLabel("Business name").fill(`Admin Bakery ${Date.now() % 10000}`);
    await apply.getByLabel("Category").selectOption("food");
    await apply.getByLabel(/Country/).fill("ET");
    await apply.getByRole("button", { name: "Apply" }).click();
  }
  await expect(verification).toBeVisible();
  await expect(page.getByRole("heading", { name: "Your campaigns" })).toBeVisible();
  await page.waitForLoadState("networkidle");
  await expectAccessible(page, "business-self-service");
  // The ads ops pages are not offered.
  await expect(page.getByRole("link", { name: "Creative review" })).toHaveCount(0);
});
