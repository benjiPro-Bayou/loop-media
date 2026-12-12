"use client";
import { ProblemError, unwrap } from "@loop/api-client";
import { Avatar, Icon, ProblemNotice } from "@loop/ui";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { AppShell } from "@/components/AppShell";
import { useApi } from "@/lib/api";
import { CATEGORY_LABEL, money, type Product } from "@/lib/shop";

// Product page: photos, price, seller and stock, with Add to cart and Buy
// now (adds it, then opens the cart).
function detail(e: unknown): string {
  return e instanceof ProblemError ? (e.problem.detail ?? e.message) : e instanceof Error ? e.message : String(e);
}

export default function ProductPage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const { api, me } = useApi();
  const [product, setProduct] = useState<Product | null>(null);
  const [inCart, setInCart] = useState(0);
  const [photo, setPhoto] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const [note, setNote] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!me) return;
    api
      .GET("/shop/products/{product_id}", { params: { path: { product_id: id } } })
      .then((r) => setProduct(unwrap(r)))
      .catch((e) => setError(detail(e)));
    api
      .GET("/shop/cart")
      .then((r) => setInCart(unwrap(r).items.find((l) => l.product.id === id)?.quantity ?? 0))
      .catch(() => undefined);
  }, [api, me, id]);

  const add = async (thenCart: boolean) => {
    setBusy(true);
    setNote(null);
    try {
      const cart = unwrap(await api.PUT("/shop/cart/{product_id}", { params: { path: { product_id: id } }, body: { quantity: inCart + 1 } }));
      setInCart(cart.items.find((l) => l.product.id === id)?.quantity ?? 0);
      if (thenCart) router.push("/shop/cart");
      else setNote("Added to your cart.");
    } catch (e) {
      setError(detail(e));
    } finally {
      setBusy(false);
    }
  };
  const own = product && me?.id === product.seller_id;
  const canBuy = product && product.status === "live" && product.stock > inCart && !own;

  return (
    <AppShell>
      <div className="an-page">
        <p className="muted small">
          <Link href="/shop">Shop</Link>
          {product ? ` · ${CATEGORY_LABEL[product.category]}` : ""}
        </p>
        {error ? <ProblemNotice title="Something went wrong" detail={error} /> : null}
        {product ? (
          <div className="shop-product">
            <div className="shop-gallery">
              {product.images[photo] ? <img src={product.images[photo].url} alt={`${product.title}, photo ${photo + 1} of ${product.images.length}`} /> : <span className="shop-noimg" aria-hidden />}
              {product.images.length > 1 ? (
                <div className="shop-thumbs">
                  {product.images.map((img, i) => (
                    <button key={img.id} type="button" aria-label={`Photo ${i + 1}`} aria-pressed={i === photo} onClick={() => setPhoto(i)}>
                      <img src={img.url} alt="" />
                    </button>
                  ))}
                </div>
              ) : null}
            </div>
            <div className="shop-info">
              <p className="shop-price shop-price-lg">{money(product.price)}</p>
              <h1 className="shop-h1">{product.title}</h1>
              <p className="muted small">
                {product.sold > 0 ? `${product.sold.toLocaleString("en")} sold · ` : ""}
                {product.stock > 0 ? `${product.stock} in stock` : "Sold out"}
              </p>
              <div className="sc-banner">
                <Avatar name={product.seller_name} size={36} />
                <div>
                  <div className="sc-title">{product.seller_name}</div>
                  <div className="muted small">Ships with tracking · returns within 7 days of delivery</div>
                </div>
              </div>
              {product.description ? <p className="shop-desc">{product.description}</p> : null}
              {own ? (
                <p className="muted small">
                  This is your product. <Link href={`/seller/products/${product.id}`}>Edit it in Seller Center</Link>.
                </p>
              ) : null}
              {note ? (
                <p className="sc-banner" role="status">
                  <Icon name="check_circle" size={20} /> {note} <Link href="/shop/cart">View cart</Link>
                </p>
              ) : null}
              <div className="sc-actions">
                <button type="button" className="lp-btn" disabled={!canBuy || busy} onClick={() => void add(false)}>
                  {inCart ? `In cart (${inCart}) · Add one` : "Add to cart"}
                </button>
                <button type="button" className="lp-btn" data-variant="primary" disabled={!canBuy || busy} onClick={() => void add(true)}>
                  Buy now
                </button>
              </div>
            </div>
          </div>
        ) : null}
      </div>
    </AppShell>
  );
}
