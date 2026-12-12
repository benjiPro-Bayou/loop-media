"use client";
import { ProblemError, unwrap, type Schemas } from "@loop/api-client";
import { ProblemNotice } from "@loop/ui";
import Link from "next/link";
import { useEffect, useState } from "react";
import { AppShell } from "@/components/AppShell";
import { useApi } from "@/lib/api";
import { money, orderPill, RETURN_REASON_LABEL, TRACKING, type Order } from "@/lib/shop";

// My orders: what the caller bought, with the buyer's actions (pay,
// cancel before shipping, confirm it arrived, return within 7 days and
// send an approved return back).
const RETURN_DAYS = 7;
const REASONS = Object.keys(RETURN_REASON_LABEL) as Schemas["ReturnReason"][];

function detail(e: unknown): string {
  return e instanceof ProblemError ? (e.problem.detail ?? e.message) : e instanceof Error ? e.message : String(e);
}

export default function OrdersPage() {
  const { api, me } = useApi();
  const [items, setItems] = useState<Order[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    if (!me) return;
    api
      .GET("/shop/orders", { params: { query: { limit: 50 } } })
      .then((r) => setItems(unwrap(r).items))
      .catch((e) => setError(detail(e)));
  }, [api, me]);
  const replace = (o: Order) => setItems((prev) => prev?.map((x) => (x.id === o.id ? o : x)) ?? null);

  return (
    <AppShell>
      <div className="an-page">
        <p className="muted small">
          <Link href="/shop">Shop</Link> · My orders
        </p>
        <h1 className="live-h1">My orders</h1>
        {error ? <ProblemNotice title="Could not load your orders" detail={error} /> : null}
        {items && items.length === 0 ? (
          <p className="muted">
            No orders yet. <Link href="/shop">Browse the Shop</Link>.
          </p>
        ) : null}
        {items?.map((o) => (
          <OrderCard key={o.id} o={o} onChange={replace} />
        ))}
      </div>
    </AppShell>
  );
}

function OrderCard({ o, onChange }: { o: Order; onChange: (o: Order) => void }) {
  const { api } = useApi();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [returning, setReturning] = useState(false);
  const [reason, setReason] = useState<Schemas["ReturnReason"]>("damaged");
  const [details, setDetails] = useState("");
  const [carrier, setCarrier] = useState("");
  const [tracking, setTracking] = useState("");
  const pill = orderPill(o);
  const path = { order_id: o.id };
  const returnOpen = o.status === "delivered" && !o.return && o.delivered_at && Date.now() - Date.parse(o.delivered_at) < RETURN_DAYS * 86_400_000;

  const run = async (call: () => Promise<{ data?: Order; error?: { detail?: string; title?: string } }>) => {
    setBusy(true);
    setError(null);
    const r = await call();
    setBusy(false);
    if (r.error || !r.data) setError(r.error?.detail ?? r.error?.title ?? "That didn’t work. Try again.");
    else {
      setReturning(false);
      onChange(r.data);
    }
  };

  return (
    <article className="an-card shop-order" id={o.id} aria-label={`Order from ${o.seller_name}`}>
      <header className="shop-total">
        <div>
          <div className="sc-title">{o.seller_name}</div>
          <div className="muted small">
            Ordered {new Date(o.created_at).toLocaleDateString("en", { month: "short", day: "numeric", year: "numeric" })} · <span className="mono">{o.id.slice(0, 8).toUpperCase()}</span>
          </div>
        </div>
        <span className="sc-pill" data-tone={pill.tone}>
          {pill.label}
        </span>
      </header>
      <ul className="shop-lines">
        {o.items.map((it) => (
          <li key={it.product_id} className="shop-line">
            {it.image_url ? <img className="sc-thumb" src={it.image_url} alt="" /> : <span className="sc-thumb" aria-hidden />}
            <div className="shop-line-main">
              <Link href={`/shop/${it.product_id}`} className="sc-title">
                {it.title}
              </Link>
              <span className="muted small">
                {it.quantity} × {money(it.price)}
              </span>
            </div>
          </li>
        ))}
      </ul>
      <div className="shop-total">
        <span className="muted small">
          {o.tracking_number ? `${o.carrier} · tracking ${o.tracking_number}` : o.status === "paid" ? "The seller is preparing it." : null}
          {o.cancel_reason && (o.status === "cancelled" || o.status === "refunded") ? `Reason: ${o.cancel_reason.replace(/_/g, " ")}` : null}
          {o.return?.seller_note ? ` Seller: “${o.return.seller_note}”` : null}
        </span>
        <strong>{money(o.total)}</strong>
      </div>
      <div className="sc-actions">
        {o.status === "pending_payment" && o.checkout_url ? (
          <a className="lp-btn" data-variant="primary" href={o.checkout_url}>
            Pay now
          </a>
        ) : null}
        {o.status === "shipped" ? (
          <button type="button" className="lp-btn" data-variant="primary" disabled={busy} onClick={() => void run(() => api.POST("/shop/orders/{order_id}/received", { params: { path } }))}>
            I got it
          </button>
        ) : null}
        {o.status === "pending_payment" || o.status === "paid" ? (
          <button type="button" className="lp-btn" disabled={busy} onClick={() => void run(() => api.POST("/shop/orders/{order_id}/cancel", { params: { path }, body: {} }))}>
            {o.status === "paid" ? "Cancel and get a refund" : "Cancel order"}
          </button>
        ) : null}
        {returnOpen && !returning ? (
          <button type="button" className="lp-btn" onClick={() => setReturning(true)}>
            Return this order
          </button>
        ) : null}
      </div>
      {returning ? (
        <form
          className="sc-form"
          onSubmit={(e) => {
            e.preventDefault();
            void run(() => api.POST("/shop/orders/{order_id}/return", { params: { path }, body: { reason, ...(details.trim() ? { details: details.trim() } : {}) } }));
          }}
        >
          <label>
            Why are you returning it?
            <select value={reason} onChange={(e) => setReason(e.target.value as Schemas["ReturnReason"])}>
              {REASONS.map((r) => (
                <option key={r} value={r}>
                  {RETURN_REASON_LABEL[r][0]!.toUpperCase() + RETURN_REASON_LABEL[r].slice(1)}
                </option>
              ))}
            </select>
          </label>
          <label>
            Anything the seller should know (optional)
            <textarea value={details} onChange={(e) => setDetails(e.target.value)} maxLength={1000} rows={3} />
          </label>
          <div className="sc-actions">
            <button type="submit" className="lp-btn" data-variant="primary" disabled={busy}>
              Ask the seller
            </button>
            <button type="button" className="lp-btn" onClick={() => setReturning(false)}>
              Back
            </button>
          </div>
        </form>
      ) : null}
      {o.return?.status === "approved" ? (
        <form
          className="sc-inline-form"
          onSubmit={(e) => {
            e.preventDefault();
            void run(() => api.POST("/shop/orders/{order_id}/return/shipment", { params: { path }, body: { carrier: carrier.trim(), tracking_number: tracking.trim() } }));
          }}
        >
          <label>
            Carrier
            <input value={carrier} onChange={(e) => setCarrier(e.target.value)} maxLength={40} required />
          </label>
          <label>
            Tracking number
            <input value={tracking} onChange={(e) => setTracking(e.target.value)} maxLength={40} required />
          </label>
          <button type="submit" className="lp-btn" data-variant="primary" disabled={busy || carrier.trim().length < 2 || !TRACKING.test(tracking.trim())}>
            I sent it back
          </button>
        </form>
      ) : null}
      {error ? (
        <p className="sc-banner" data-tone="bad" role="alert">
          {error}
        </p>
      ) : null}
    </article>
  );
}
