"use client";
import { idempotencyKey, ProblemError, unwrap } from "@loop/api-client";
import { Icon, ProblemNotice } from "@loop/ui";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { AppShell } from "@/components/AppShell";
import { useApi } from "@/lib/api";
import { bySeller, money, type Address, type CartLine } from "@/lib/shop";

// Cart (design G3): lines grouped by seller. Each seller is checked out
// on its own, since each ships its own order: the shipping address, then
// the payment provider's page.
function detail(e: unknown): string {
  return e instanceof ProblemError ? (e.problem.detail ?? e.message) : e instanceof Error ? e.message : String(e);
}

export default function CartPage() {
  const { api, me } = useApi();
  const [lines, setLines] = useState<CartLine[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [seller, setSeller] = useState<string | null>(null);

  const load = useCallback(() => {
    api
      .GET("/shop/cart")
      .then((r) => setLines(unwrap(r).items))
      .catch((e) => setError(detail(e)));
  }, [api]);
  useEffect(() => {
    if (me) load();
  }, [me, load]);
  const setQuantity = async (product: string, quantity: number) => {
    setError(null);
    try {
      setLines(unwrap(await api.PUT("/shop/cart/{product_id}", { params: { path: { product_id: product } }, body: { quantity } })).items);
    } catch (e) {
      setError(detail(e));
    }
  };
  const groups = lines ? bySeller(lines) : [];

  return (
    <AppShell>
      <div className="an-page">
        <p className="muted small">
          <Link href="/shop">Shop</Link> · Cart
        </p>
        <h1 className="live-h1">Cart</h1>
        {error ? <ProblemNotice title="Something went wrong" detail={error} /> : null}
        {lines && lines.length === 0 ? (
          <p className="muted">
            Your cart is empty. <Link href="/shop">Browse the Shop</Link>.
          </p>
        ) : null}
        {groups.map((g) => (
          <section key={g.sellerId} className="an-card shop-cart-group" aria-label={`From ${g.sellerName}`}>
            <h2 className="shop-seller">
              <Icon name="storefront" size={20} /> {g.sellerName}
            </h2>
            <ul className="shop-lines">
              {g.lines.map((l) => (
                <li key={l.product.id} className="shop-line">
                  {l.product.images[0] ? <img className="sc-thumb" src={l.product.images[0].url} alt="" /> : <span className="sc-thumb" aria-hidden />}
                  <div className="shop-line-main">
                    <Link href={`/shop/${l.product.id}`} className="sc-title">
                      {l.product.title}
                    </Link>
                    <span className="shop-price">{money(l.product.price)}</span>
                    {l.product.status !== "live" ? <span className="sc-pill" data-tone="bad">No longer on sale</span> : l.quantity > l.product.stock ? <span className="sc-pill" data-tone="warn">Only {l.product.stock} left</span> : null}
                  </div>
                  <div className="shop-stepper" role="group" aria-label={`Quantity of ${l.product.title}`}>
                    <button type="button" className="lp-btn" aria-label={l.quantity === 1 ? "Remove" : "One fewer"} onClick={() => void setQuantity(l.product.id, l.quantity - 1)}>
                      <Icon name={l.quantity === 1 ? "delete" : "remove"} size={18} />
                    </button>
                    <output aria-live="polite">{l.quantity}</output>
                    <button type="button" className="lp-btn" aria-label="One more" disabled={l.quantity >= 99} onClick={() => void setQuantity(l.product.id, l.quantity + 1)}>
                      <Icon name="add" size={18} />
                    </button>
                  </div>
                </li>
              ))}
            </ul>
            <div className="shop-total">
              <div>
                <span className="muted small">Total</span>
                <strong>{money(g.total)}</strong>
              </div>
              {seller === g.sellerId ? null : (
                <button type="button" className="lp-btn" data-variant="primary" onClick={() => setSeller(g.sellerId)}>
                  Checkout
                </button>
              )}
            </div>
            {seller === g.sellerId ? <CheckoutForm sellerId={g.sellerId} onCancel={() => setSeller(null)} /> : null}
          </section>
        ))}
        {groups.length > 1 ? <p className="muted small">Each shop ships its own order, so you check out one shop at a time.</p> : null}
      </div>
    </AppShell>
  );
}

function CheckoutForm({ sellerId, onCancel }: { sellerId: string; onCancel: () => void }) {
  const { api } = useApi();
  const [a, setA] = useState({ name: "", phone: "", line1: "", line2: "", city: "", region: "", postal_code: "", country: "ET" });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const set = (k: keyof typeof a) => (e: React.ChangeEvent<HTMLInputElement>) => setA({ ...a, [k]: k === "country" ? e.target.value.toUpperCase() : e.target.value });

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    const address: Address = {
      name: a.name.trim(),
      phone: a.phone.trim(),
      line1: a.line1.trim(),
      line2: a.line2.trim() || null,
      city: a.city.trim(),
      region: a.region.trim() || null,
      postal_code: a.postal_code.trim() || null,
      country: a.country.trim(),
    };
    try {
      const order = unwrap(await api.POST("/shop/orders", { params: { header: { "Idempotency-Key": idempotencyKey() } }, body: { seller_id: sellerId, address } }));
      if (order.checkout_url) window.location.assign(order.checkout_url);
      else window.location.assign(`/shop/orders#${order.id}`);
    } catch (err) {
      setError(detail(err));
      setBusy(false);
    }
  };

  return (
    <form className="sc-form" onSubmit={(e) => void submit(e)} aria-label="Shipping address">
      <h3 className="shop-seller">Shipping address</h3>
      <div className="sc-pair">
        <label>
          Full name
          <input value={a.name} onChange={set("name")} required maxLength={100} autoComplete="name" />
        </label>
        <label>
          Phone
          <input value={a.phone} onChange={set("phone")} required maxLength={30} autoComplete="tel" inputMode="tel" />
        </label>
      </div>
      <label>
        Address
        <input value={a.line1} onChange={set("line1")} required maxLength={200} autoComplete="address-line1" />
      </label>
      <label>
        Apartment, floor (optional)
        <input value={a.line2} onChange={set("line2")} maxLength={200} autoComplete="address-line2" />
      </label>
      <div className="sc-pair">
        <label>
          City
          <input value={a.city} onChange={set("city")} required maxLength={100} autoComplete="address-level2" />
        </label>
        <label>
          Region (optional)
          <input value={a.region} onChange={set("region")} maxLength={100} autoComplete="address-level1" />
        </label>
      </div>
      <div className="sc-pair">
        <label>
          Postal code (optional)
          <input value={a.postal_code} onChange={set("postal_code")} maxLength={20} autoComplete="postal-code" />
        </label>
        <label>
          Country code
          <input value={a.country} onChange={set("country")} required maxLength={2} pattern="[A-Z]{2}" autoComplete="country" />
        </label>
      </div>
      <p className="muted small">Only you and the seller see this address. You pay on the payment provider’s page; Loop never sees your card or mobile money details. The items are held for an hour while you pay.</p>
      {error ? (
        <p className="sc-banner" data-tone="bad" role="alert">
          {error}
        </p>
      ) : null}
      <div className="sc-actions">
        <button type="submit" className="lp-btn" data-variant="primary" disabled={busy}>
          {busy ? "Starting payment…" : "Continue to payment"}
        </button>
        <button type="button" className="lp-btn" onClick={onCancel}>
          Back
        </button>
      </div>
    </form>
  );
}
