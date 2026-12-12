"use client";
import { unwrap, type Schemas } from "@loop/api-client";
import { Icon, ProblemNotice } from "@loop/ui";
import Link from "next/link";
import { useEffect, useState } from "react";
import { AppShell } from "@/components/AppShell";
import { useApi } from "@/lib/api";
import { CATEGORY_LABEL, money, type Product, type ProductCategory } from "@/lib/shop";

// Loop Shop for buyers (ADR 0037, 0038): search, categories and the
// product grid. Products come from approved sellers after review.
const CATEGORIES = Object.keys(CATEGORY_LABEL) as ProductCategory[];

export default function ShopPage() {
  const { api, me } = useApi();
  const [q, setQ] = useState("");
  const [category, setCategory] = useState<ProductCategory | "">("");
  const [items, setItems] = useState<Product[] | null>(null);
  const [cartCount, setCartCount] = useState(0);
  const [error, setError] = useState<Error | null>(null);

  useEffect(() => {
    if (!me) return;
    const query: { limit: number; q?: string; category?: ProductCategory } = { limit: 60 };
    if (q.trim()) query.q = q.trim();
    if (category) query.category = category;
    const t = setTimeout(() => {
      api
        .GET("/shop/products", { params: { query } })
        .then((r) => setItems(unwrap(r).items))
        .catch((e: Error) => setError(e));
    }, 250);
    return () => clearTimeout(t);
  }, [api, me, q, category]);
  useEffect(() => {
    if (!me) return;
    api
      .GET("/shop/cart")
      .then((r) => setCartCount(unwrap(r).items.reduce((n: number, l: Schemas["CartLine"]) => n + l.quantity, 0)))
      .catch(() => undefined);
  }, [api, me]);

  return (
    <AppShell>
      <div className="an-page">
        <div className="an-head">
          <div>
            <h1 className="live-h1">Shop</h1>
            <p className="muted small">Products from Loop sellers. Pay on the payment provider’s page; returns within 7 days of delivery.</p>
          </div>
          <div className="sc-actions">
            <Link href="/shop/orders" className="lp-btn">
              <Icon name="receipt_long" size={20} /> My orders
            </Link>
            <Link href="/shop/cart" className="lp-btn" data-variant="primary">
              <Icon name="shopping_cart" size={20} /> Cart{cartCount ? ` (${cartCount})` : ""}
            </Link>
          </div>
        </div>
        <div className="shop-filters">
          <label className="shop-search">
            <Icon name="search" size={20} />
            <span className="sr-only">Search the Shop</span>
            <input type="search" value={q} onChange={(e) => setQ(e.target.value)} placeholder="Search Loop Shop" maxLength={100} />
          </label>
          <div className="shop-chips" role="group" aria-label="Category">
            <button type="button" className="shop-chip" aria-pressed={category === ""} onClick={() => setCategory("")}>
              All
            </button>
            {CATEGORIES.map((c) => (
              <button key={c} type="button" className="shop-chip" aria-pressed={category === c} onClick={() => setCategory(c)}>
                {CATEGORY_LABEL[c]}
              </button>
            ))}
          </div>
        </div>
        {error ? <ProblemNotice title="Could not load the Shop" detail={error.message} /> : null}
        {items && items.length === 0 ? <p className="muted">{q || category ? "Nothing matches. Try other words or another category." : "Nothing on sale yet."}</p> : null}
        <ul className="shop-grid">
          {items?.map((p) => (
            <li key={p.id}>
              <Link href={`/shop/${p.id}`} className="shop-card">
                {p.images[0] ? <img src={p.images[0].url} alt="" loading="lazy" /> : <span className="shop-noimg" aria-hidden />}
                <span className="shop-card-body">
                  <span className="sc-title">{p.title}</span>
                  <span className="shop-price">{money(p.price)}</span>
                  <span className="muted small">
                    {p.sold > 0 ? `${p.sold.toLocaleString("en")} sold · ` : ""}
                    {p.seller_name}
                  </span>
                </span>
              </Link>
            </li>
          ))}
        </ul>
      </div>
    </AppShell>
  );
}
