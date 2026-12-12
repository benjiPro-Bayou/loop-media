"use client";
import type { Schemas } from "@loop/api-client";
import { Icon } from "@loop/ui";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { useApi } from "@/lib/api";
import { money, type Product } from "@/lib/shop";

/**
 * The product pinned on a video or LIVE stream (ADR 0038). The creator
 * can pin one of their products on sale, change it or unpin it.
 */
export function PinnedProduct({ target, id, mine, pollMs = 0 }: { target: Schemas["PinTarget"]; id: string; mine: boolean; pollMs?: number }) {
  const { api, me } = useApi();
  const [pin, setPin] = useState<Schemas["ProductPin"] | null>(null);
  const [products, setProducts] = useState<Product[]>([]);
  const [choosing, setChoosing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const path = { target_type: target, target_id: id };

  const load = useCallback(async () => {
    const r = await api.GET("/shop/pins/{target_type}/{target_id}", { params: { path: { target_type: target, target_id: id } } });
    setPin(r.data ?? null);
  }, [api, target, id]);
  useEffect(() => {
    if (!me) return;
    void load();
    if (!pollMs) return;
    const t = setInterval(() => void load(), pollMs);
    return () => clearInterval(t);
  }, [me, load, pollMs]);
  useEffect(() => {
    if (!me || !mine) return;
    api
      .GET("/shop/seller/products", { params: { query: { status: "live", limit: 50 } } })
      .then((r) => setProducts(r.data?.items ?? []))
      .catch(() => undefined);
  }, [api, me, mine]);

  const choose = async (product: string) => {
    setError(null);
    const r = product
      ? await api.PUT("/shop/pins/{target_type}/{target_id}", { params: { path }, body: { product_id: product } })
      : await api.DELETE("/shop/pins/{target_type}/{target_id}", { params: { path } });
    if (r.error) setError(r.error.detail ?? r.error.title);
    else {
      setPin(product && r.data ? (r.data as Schemas["ProductPin"]) : null);
      setChoosing(false);
    }
  };

  if (!pin && !(mine && products.length)) return null;
  return (
    <div className="pin-box">
      {pin ? (
        <Link href={`/shop/${pin.product.id}`} className="pin-card">
          {pin.product.images[0] ? <img className="sc-thumb" src={pin.product.images[0].url} alt="" /> : <span className="sc-thumb" aria-hidden />}
          <span className="shop-line-main">
            <span className="muted small">
              <Icon name="push_pin" size={14} /> Pinned product
            </span>
            <span className="sc-title">{pin.product.title}</span>
            <span className="shop-price">{money(pin.product.price)}</span>
          </span>
          <Icon name="shopping_bag" size={20} />
        </Link>
      ) : null}
      {mine && !choosing ? (
        <button type="button" className="lp-btn" onClick={() => setChoosing(true)}>
          <Icon name="push_pin" size={18} /> {pin ? "Change pinned product" : "Pin a product"}
        </button>
      ) : null}
      {choosing ? (
        <label className="pin-select">
          Product to pin
          <select defaultValue={pin?.product.id ?? ""} onChange={(e) => void choose(e.target.value)}>
            <option value="">{pin ? "Unpin" : "Choose…"}</option>
            {products.map((p) => (
              <option key={p.id} value={p.id}>
                {p.title}
              </option>
            ))}
          </select>
        </label>
      ) : null}
      {error ? (
        <p className="sc-banner" data-tone="bad" role="alert">
          {error}
        </p>
      ) : null}
    </div>
  );
}
