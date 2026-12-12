import { unwrap, type Schemas } from "@loop/api-client";
import * as Crypto from "expo-crypto";
import * as WebBrowser from "expo-web-browser";
import { useCallback, useEffect, useState } from "react";
import { useApi } from "./api";

// The Shop for buyers (ADR 0037, ADR 0038): browsing, the cart, checkout
// on the payment provider's page and orders. Checkout is per seller: each
// seller ships their own order.
export type Product = Schemas["Product"];
export type CartLine = Schemas["CartLine"];
export type Order = Schemas["Order"];
export type Address = Schemas["ShippingAddress"];
export type ProductCategory = Schemas["ProductCategory"];

export const CATEGORIES: { id: ProductCategory | ""; label: string }[] = [
  { id: "", label: "For you" },
  { id: "fashion", label: "Fashion" },
  { id: "beauty", label: "Beauty" },
  { id: "home", label: "Home" },
  { id: "kitchen", label: "Kitchen" },
  { id: "electronics", label: "Electronics" },
  { id: "sports", label: "Sports" },
  { id: "toys", label: "Toys" },
  { id: "books", label: "Books" },
  { id: "crafts", label: "Crafts" },
  { id: "other", label: "Other" },
];

export const ORDER_STATUS: Record<Order["status"], string> = {
  pending_payment: "Waiting for payment",
  paid: "Paid, waiting to ship",
  shipped: "On its way",
  delivered: "Delivered",
  completed: "Completed",
  cancelled: "Cancelled",
  refunded: "Refunded",
};

export const RETURN_STATUS: Record<NonNullable<Order["return"]>["status"], string> = {
  requested: "Return requested",
  approved: "Return approved: send it back",
  declined: "Return declined",
  shipped_back: "Sent back",
  refunded: "Return refunded",
};

export const RETURN_REASONS: { id: Schemas["ReturnReason"]; label: string }[] = [
  { id: "damaged", label: "Arrived damaged" },
  { id: "not_as_described", label: "Not as described" },
  { id: "wrong_item", label: "Wrong item" },
  { id: "changed_mind", label: "Changed my mind" },
  { id: "other", label: "Something else" },
];

/** 250000 ETB → "ETB 2,500.00". */
export function money(m: Schemas["Money"], qty = 1): string {
  const minor = m.minor_units * qty;
  return `${m.currency} ${Math.floor(minor / 100).toLocaleString("en")}.${String(minor % 100).padStart(2, "0")}`;
}

function message(e: { detail?: string; title?: string } | undefined): string {
  return e?.detail ?? e?.title ?? "Something went wrong. Try again.";
}

export function useProducts(q: string, category: string): { items: Product[]; loading: boolean } {
  const { api, me } = useApi();
  const [items, setItems] = useState<Product[]>([]);
  const [loading, setLoading] = useState(true);
  useEffect(() => {
    if (!me) return;
    setLoading(true);
    const query: { q?: string; category?: ProductCategory; limit: number } = { limit: 40 };
    if (q.trim()) query.q = q.trim();
    if (category) query.category = category as ProductCategory;
    const t = setTimeout(() => {
      api
        .GET("/shop/products", { params: { query } })
        .then((r) => setItems(unwrap(r).items))
        .catch(() => setItems([]))
        .finally(() => setLoading(false));
    }, 250);
    return () => clearTimeout(t);
  }, [api, me, q, category]);
  return { items, loading };
}

export function useProduct(id: string | undefined): { product: Product | null; error: string | null } {
  const { api, me } = useApi();
  const [product, setProduct] = useState<Product | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    if (!me || !id) return;
    api.GET("/shop/products/{product_id}", { params: { path: { product_id: id } } }).then((r) => {
      if (r.error) setError(message(r.error));
      else setProduct(r.data);
    });
  }, [api, me, id]);
  return { product, error };
}

export type CartState = {
  lines: CartLine[];
  loading: boolean;
  refresh: () => Promise<void>;
  /** Sets a product's quantity (0 removes it); resolves to an error message or null. */
  setQuantity: (product: string, quantity: number) => Promise<string | null>;
};

export function useCart(): CartState {
  const { api, me } = useApi();
  const [lines, setLines] = useState<CartLine[]>([]);
  const [loading, setLoading] = useState(true);
  const refresh = useCallback(async () => {
    if (!me) return;
    try {
      setLines(unwrap(await api.GET("/shop/cart")).items);
    } catch {
      // keep what we have
    } finally {
      setLoading(false);
    }
  }, [api, me]);
  useEffect(() => {
    void refresh();
  }, [refresh]);
  const setQuantity = useCallback(
    async (product: string, quantity: number) => {
      const r = await api.PUT("/shop/cart/{product_id}", { params: { path: { product_id: product } }, body: { quantity } });
      if (r.error) return message(r.error);
      setLines(r.data.items);
      return null;
    },
    [api],
  );
  return { lines, loading, refresh, setQuantity };
}

/** Cart lines grouped by seller, in cart order. */
export function bySeller(lines: CartLine[]): { sellerId: string; sellerName: string; lines: CartLine[]; total: Schemas["Money"] }[] {
  const groups = new Map<string, { sellerId: string; sellerName: string; lines: CartLine[]; total: Schemas["Money"] }>();
  for (const l of lines) {
    const g = groups.get(l.product.seller_id) ?? {
      sellerId: l.product.seller_id,
      sellerName: l.product.seller_name,
      lines: [],
      total: { currency: l.product.price.currency, minor_units: 0 },
    };
    g.lines.push(l);
    g.total = { ...g.total, minor_units: g.total.minor_units + l.product.price.minor_units * l.quantity };
    groups.set(g.sellerId, g);
  }
  return [...groups.values()];
}

const POLL_MS = 2_000;
const WAIT_MS = 120_000;

/**
 * Checks out one seller's lines: creates the order, opens the provider's
 * checkout and waits for the payment. Resolves to the order (paid or still
 * waiting) or an error message.
 */
export function useCheckout(): (seller: string, address: Address) => Promise<{ order?: Order; error?: string }> {
  const { api } = useApi();
  return useCallback(
    async (seller: string, address: Address) => {
      const r = await api.POST("/shop/orders", {
        params: { header: { "Idempotency-Key": Crypto.randomUUID() } },
        body: { seller_id: seller, address },
      });
      if (r.error) return { error: message(r.error) };
      let order = r.data;
      if (order.checkout_url) await WebBrowser.openBrowserAsync(order.checkout_url);
      const until = Date.now() + WAIT_MS;
      while (order.status === "pending_payment" && Date.now() < until) {
        await new Promise((res) => setTimeout(res, POLL_MS));
        const s = await api.GET("/shop/orders/{order_id}", { params: { path: { order_id: order.id } } });
        if (s.data) order = s.data;
      }
      return { order };
    },
    [api],
  );
}

export function useOrders(key = 0): { items: Order[]; loading: boolean } {
  const { api, me } = useApi();
  const [items, setItems] = useState<Order[]>([]);
  const [loading, setLoading] = useState(true);
  useEffect(() => {
    if (!me) return;
    api
      .GET("/shop/orders", { params: { query: { limit: 50 } } })
      .then((r) => setItems(unwrap(r).items))
      .catch(() => undefined)
      .finally(() => setLoading(false));
  }, [api, me, key]);
  return { items, loading };
}

export type OrderAction =
  | { kind: "cancel"; reason?: string }
  | { kind: "received" }
  | { kind: "return"; reason: Schemas["ReturnReason"]; details?: string }
  | { kind: "return-shipment"; carrier: string; tracking_number: string };

export function useOrder(id: string | undefined): {
  order: Order | null;
  error: string | null;
  act: (a: OrderAction) => Promise<string | null>;
} {
  const { api, me } = useApi();
  const [order, setOrder] = useState<Order | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    if (!me || !id) return;
    api.GET("/shop/orders/{order_id}", { params: { path: { order_id: id } } }).then((r) => {
      if (r.error) setError(message(r.error));
      else setOrder(r.data);
    });
  }, [api, me, id]);
  const act = useCallback(
    async (a: OrderAction) => {
      if (!id) return null;
      const path = { order_id: id };
      const r =
        a.kind === "cancel"
          ? await api.POST("/shop/orders/{order_id}/cancel", { params: { path }, body: a.reason ? { reason: a.reason } : {} })
          : a.kind === "received"
            ? await api.POST("/shop/orders/{order_id}/received", { params: { path } })
            : a.kind === "return"
              ? await api.POST("/shop/orders/{order_id}/return", { params: { path }, body: { reason: a.reason, ...(a.details ? { details: a.details } : {}) } })
              : await api.POST("/shop/orders/{order_id}/return/shipment", { params: { path }, body: { carrier: a.carrier, tracking_number: a.tracking_number } });
      if (r.error) return message(r.error);
      setOrder(r.data);
      return null;
    },
    [api, id],
  );
  return { order, error, act };
}

export type PinTarget = Schemas["PinTarget"];

/**
 * The product pinned on a video or LIVE stream (null when none), and for
 * the creator, pinning one of their own products on sale.
 */
export function usePinned(
  target: PinTarget,
  id: string | undefined,
  pollMs = 0,
): { pin: Schemas["ProductPin"] | null; pinProduct: (product: string | null) => Promise<string | null> } {
  const { api, me } = useApi();
  const [pin, setPin] = useState<Schemas["ProductPin"] | null>(null);
  const load = useCallback(async () => {
    if (!id) return;
    const r = await api.GET("/shop/pins/{target_type}/{target_id}", { params: { path: { target_type: target, target_id: id } } });
    setPin(r.data ?? null);
  }, [api, target, id]);
  useEffect(() => {
    if (!me || !id) return;
    void load();
    if (!pollMs) return;
    const t = setInterval(() => void load(), pollMs);
    return () => clearInterval(t);
  }, [me, id, load, pollMs]);
  const pinProduct = useCallback(
    async (product: string | null) => {
      if (!id) return null;
      const path = { target_type: target, target_id: id };
      if (product === null) {
        const r = await api.DELETE("/shop/pins/{target_type}/{target_id}", { params: { path } });
        if (r.error) return message(r.error);
        setPin(null);
        return null;
      }
      const r = await api.PUT("/shop/pins/{target_type}/{target_id}", { params: { path }, body: { product_id: product } });
      if (r.error) return message(r.error);
      setPin(r.data);
      return null;
    },
    [api, target, id],
  );
  return { pin, pinProduct };
}

/** The caller's products on sale (empty when they don't sell). */
export function useMyLiveProducts(enabled: boolean): Product[] {
  const { api, me } = useApi();
  const [items, setItems] = useState<Product[]>([]);
  useEffect(() => {
    if (!enabled || !me) return;
    api
      .GET("/shop/seller/products", { params: { query: { status: "live", limit: 50 } } })
      .then((r) => setItems(r.data?.items ?? []))
      .catch(() => undefined);
  }, [api, me, enabled]);
  return items;
}
