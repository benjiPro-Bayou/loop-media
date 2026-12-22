import { expect, test } from "@playwright/test";

// Changing the password from Settings, and "Forgot password?" by email
// (ADR 0061), with an account made for the test. Development mail goes to
// Mailpit.
const MAIL = process.env.LOOP_MAIL_URL ?? "http://localhost:8025";

/** The link in the newest email to an address. */
async function emailedLink(to: string): Promise<string> {
  for (let i = 0; i < 30; i++) {
    const found = (await (await fetch(`${MAIL}/api/v1/search?query=${encodeURIComponent(`to:${to}`)}`)).json()) as { messages: { ID: string }[] };
    if (found.messages[0]) {
      const m = (await (await fetch(`${MAIL}/api/v1/message/${found.messages[0].ID}`)).json()) as { Text: string };
      const link = /https?:\/\/\S+action-token\S+/.exec(m.Text)?.[0];
      if (link) return link;
    }
    await new Promise((r) => setTimeout(r, 500));
  }
  throw new Error(`no email with a link for ${to}`);
}

test("change the password in Settings, then reset a forgotten one by email", async ({ page }) => {
  const name = `pw${Date.now()}`;
  const email = `${name}@loop.test`;
  const [first, second, third] = ["first-Password-1", "second-Password-2", "third-Password-3"];

  await page.goto("/signup");
  await page.locator("#username").fill(name);
  await page.locator("#email").fill(email);
  await page.locator("#firstName").fill("Pass");
  await page.locator("#lastName").fill("Word");
  await page.locator("#birthdate").fill("1995-05-05");
  await page.locator("#password").fill(first!);
  await page.locator("#password-confirm").fill(first!);
  await page.locator("input[type=submit], button[type=submit]").first().click();
  // A new account lands on the welcome page.
  await expect(page.getByRole("heading", { name: /^Welcome to Loop/ })).toBeVisible();

  const signIn = async (password: string) => {
    await page.locator("#username").fill(name);
    await page.locator("#password").fill(password);
    await page.locator("#kc-login").click();
  };
  const signOut = async () => {
    await page.goto("/settings");
    await page.getByRole("button", { name: "Sign out" }).click();
    await page.locator("#kc-logout").click({ timeout: 3000 }).catch(() => undefined);
    await expect(page.locator("#kc-login")).toBeVisible();
  };

  // Settings opens Keycloak's own page and comes back.
  await page.goto("/settings");
  await page.getByRole("button", { name: "Change password" }).click();
  await page.locator("#password-new").fill(second!);
  await page.locator("#password-confirm").fill(second!);
  await page.locator("#kc-passwd-update-form [type=submit]").first().click();
  await expect(page.getByText("Your password was changed.")).toBeVisible();

  await signOut();
  await signIn(first!);
  await expect(page.locator("#input-error, #input-error-username, .kc-feedback-text").first()).toBeVisible();
  await signIn(second!);
  await expect(page.getByRole("button", { name: "Sign out" }).or(page.getByRole("tab", { name: "For You" }))).toBeVisible();

  // Forgot it: the emailed link sets a new one.
  await signOut();
  await page.getByRole("link", { name: /forgot password/i }).click();
  await page.locator("#username").fill(email);
  await page.locator("[type=submit]").first().click();
  await page.goto(await emailedLink(email));
  await page.locator("#password-new").fill(third!);
  await page.locator("#password-confirm").fill(third!);
  await page.locator("#kc-passwd-update-form [type=submit]").first().click();
  await expect(page.getByText(/account has been updated/i).or(page.getByRole("tab", { name: "For You" }))).toBeVisible();
});
