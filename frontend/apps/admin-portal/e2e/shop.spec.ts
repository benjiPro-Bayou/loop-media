import { expect, test } from "@playwright/test";
import { expectAccessible } from "../../web-client/e2e/a11y";
import { devPassword, resetOtp, staffSignIn } from "../../web-client/e2e/stack";

const API = process.env.LOOP_API_URL ?? "http://localhost:8080";
// A 1 x 1 PNG: the shop stores it re-encoded as a JPEG.
const PNG = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==", "base64");

async function creatorToken(): Promise<string> {
  const r = await fetch(`${API}/auth/realms/loop/protocol/openid-connect/token`, {
    method: "POST",
    body: new URLSearchParams({ grant_type: "password", client_id: "loop-dev-cli", username: "creator", password: devPassword("creator") }),
  });
  return ((await r.json()) as { access_token: string }).access_token;
}

async function call<T>(token: string, method: string, path: string, body?: unknown, idem = false): Promise<T> {
  const headers: Record<string, string> = { Authorization: `Bearer ${token}` };
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (idem) headers["Idempotency-Key"] = crypto.randomUUID();
  const r = await fetch(`${API}/v1${path}`, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
  if (!r.ok) throw new Error(`${method} ${path}: ${r.status} ${await r.text()}`);
  return (await r.json()) as T;
}

test("moderator approves a seller and their product, which then goes on sale", async ({ page }) => {
  const token = await creatorToken();
  const shopName = "E2E Leather";
  const seller = await call<{ status: string; currency: string }>(token, "PUT", "/shop/seller", { name: shopName, country: "ET", currency: "ETB" }).catch(async () =>
    call<{ status: string; currency: string }>(token, "GET", "/shop/seller"),
  );

  resetOtp("staff");
  await page.goto("/");
  await staffSignIn(page, "staff");
  await page.getByRole("link", { name: "Shop review" }).click();
  await expect(page.getByRole("heading", { name: "Shop review" })).toBeVisible();

  // Seller verification (skipped when an earlier run approved the shop).
  if (seller.status === "pending") {
    await page.getByRole("tab", { name: "Sellers" }).click();
    const row = page.getByRole("row").filter({ hasText: shopName });
    await expect(row).toBeVisible();
    await page.waitForLoadState("networkidle");
    await expectAccessible(page, "admin-shop-sellers");
    await row.getByRole("button", { name: "Approve" }).click();
    await expect(row).toHaveCount(0);
  }

  // The seller lists a product with a photo and submits it.
  const title = `E2E wallet ${Date.now()}`;
  const p = await call<{ id: string }>(token, "POST", "/shop/seller/products", { title, category: "fashion", price: { currency: "ETB", minor_units: 250000 }, stock: 5 }, true);
  const up = await fetch(`${API}/v1/shop/seller/products/${p.id}/images`, {
    method: "POST",
    headers: { Authorization: `Bearer ${token}`, "Content-Type": "image/png", "Idempotency-Key": crypto.randomUUID() },
    body: PNG,
  });
  expect(up.status).toBe(201);
  await call(token, "POST", `/shop/seller/products/${p.id}/submit`);

  // Product review: the photo is served from the media bucket.
  // Switching tabs loads the queue again.
  await page.getByRole("tab", { name: "Sellers" }).click();
  await page.getByRole("tab", { name: "Products in review" }).click();
  const card = page.getByRole("listitem").filter({ hasText: title });
  await expect(card).toBeVisible();
  await expect.poll(() => card.locator("img").first().evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0);
  await page.waitForLoadState("networkidle");
  await expectAccessible(page, "admin-shop-products");
  await card.getByRole("button", { name: "Approve" }).click();
  await expect(card).toHaveCount(0);

  const shop = await call<{ items: { id: string }[] }>(token, "GET", `/shop/products?q=${encodeURIComponent(title)}`);
  expect(shop.items.map((i) => i.id)).toContain(p.id);
});
