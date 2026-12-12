"use client";
import { unwrap, type Schemas } from "@loop/api-client";
import { Icon, onTabListKeyDown, ProblemNotice } from "@loop/ui";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { AppShell } from "@/components/AppShell";
import { useApi } from "@/lib/api";
import { money, orderPill, RETURN_REASON_LABEL, TRACKING, type Order } from "@/lib/shop";

// Seller Center orders and returns (design "Seller Center returns", ADR
// 0038): ship paid orders with a tracking number, decide on returns and
// confirm returned items, which refunds the buyer.
const TABS: { label: string; status?: Schemas["OrderStatus"]; returns?: boolean }[] = [
  { label: "To ship", status: "paid" },
  { label: "Shipped", status: "shipped" },
  { label: "Returns", status: "delivered", returns: true },
  { label: "All" },
];

export default function SellerOrdersPage() {
  const { api, me } = useApi();
  const [tab, setTab] = useState(0);
  const [items, setItems] = useState<Order[] | null>(null);
  const [next, setNext] = useState<string | null>(null);
  const [error, setError] = useState<Error | null>(null);
  const t = TABS[tab]!;

  const load = useCallback(
    (cursor: string | null) => {
      const query: { limit: number; status?: Schemas["OrderStatus"]; cursor?: string } = { limit: 50 };
      if (t.status) query.status = t.status;
      if (cursor) query.cursor = cursor;
      api
        .GET("/shop/seller/orders", { params: { query } })
        .then((r) => {
          const page = unwrap(r);
          const rows = t.returns ? page.items.filter((o) => o.return) : page.items;
          setItems((prev) => (cursor && prev ? [...prev, ...rows] : rows));
          setNext(page.next_cursor);
        })
        .catch((e: Error) => setError(e));
    },
    [api, t.status, t.returns],
  );
  useEffect(() => {
    if (!me) return;
    setItems(null);
    load(null);
  }, [me, load]);
  const replace = (o: Order) => setItems((prev) => prev?.map((x) => (x.id === o.id ? o : x)) ?? null);

  return (
    <AppShell suffix="Seller Center">
      <div className="an-page">
        <div className="an-head">
          <div>
            <p className="muted small">
              <Link href="/seller">Products</Link> · Orders
            </p>
            <h1 className="live-h1">Orders and returns</h1>
          </div>
        </div>
        {error ? <ProblemNotice title="Could not load orders" detail={error.message} /> : null}
        <div className="an-tabs" role="tablist" onKeyDown={onTabListKeyDown} aria-label="Order states">
          {TABS.map((x, i) => (
            <button key={x.label} type="button" role="tab" aria-selected={i === tab} tabIndex={i === tab ? 0 : -1} className="an-tab" onClick={() => setTab(i)}>
              {x.label}
            </button>
          ))}
        </div>
        <div role="tabpanel" aria-label={t.label} className="an-card sc-table-wrap">
          {items && items.length === 0 ? <p className="muted">Nothing here right now.</p> : null}
          {items && items.length > 0 ? (
            <table className="an-table sc-table">
              <thead>
                <tr>
                  <th scope="col">Order</th>
                  <th scope="col">Items</th>
                  <th scope="col">Ship to</th>
                  <th scope="col">Amount</th>
                  <th scope="col">Placed</th>
                  <th scope="col">Action</th>
                </tr>
              </thead>
              <tbody>
                {items.map((o) => (
                  <OrderRow key={o.id} o={o} onChange={replace} />
                ))}
              </tbody>
            </table>
          ) : null}
          {next ? (
            <button type="button" className="lp-btn" onClick={() => load(next)}>
              Load more
            </button>
          ) : null}
        </div>
        <p className="muted small">
          Ship within 3 days with a tracking number. Buyers can return within 7 days of delivery; they are refunded in full when the item comes back. Money for an order reaches your
          balance 7 days after delivery, less Loop’s 5% commission.
        </p>
      </div>
    </AppShell>
  );
}

function OrderRow({ o, onChange }: { o: Order; onChange: (o: Order) => void }) {
  const { api } = useApi();
  const [shipping, setShipping] = useState(false);
  const [carrier, setCarrier] = useState("");
  const [tracking, setTracking] = useState("");
  const [declining, setDeclining] = useState(false);
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const pill = orderPill(o);
  const a = o.address;
  const path = { order_id: o.id };

  const run = async (call: () => Promise<{ data?: Order; error?: { detail?: string; title?: string } }>) => {
    setBusy(true);
    setError(null);
    const r = await call();
    setBusy(false);
    if (r.error || !r.data) setError(r.error?.detail ?? r.error?.title ?? "That didn’t work. Try again.");
    else {
      setShipping(false);
      setDeclining(false);
      onChange(r.data);
    }
  };
  const ship = (e: React.FormEvent) => {
    e.preventDefault();
    void run(() => api.POST("/shop/orders/{order_id}/shipment", { params: { path }, body: { carrier: carrier.trim(), tracking_number: tracking.trim() } }));
  };

  return (
    <tr>
      <td className="mono">{o.id.slice(0, 8).toUpperCase()}</td>
      <td>
        <div className="sc-order-items">
          {o.items[0]?.image_url ? <img className="sc-thumb" src={o.items[0].image_url} alt="" /> : <span className="sc-thumb" aria-hidden />}
          <div>
            <div className="sc-title">{o.items.map((i) => (i.quantity > 1 ? `${i.quantity} × ${i.title}` : i.title)).join(", ")}</div>
            {o.return ? (
              <div className="muted small">
                Reason: {RETURN_REASON_LABEL[o.return.reason]}
                {o.return.details ? ` · “${o.return.details}”` : ""}
              </div>
            ) : null}
            {o.tracking_number ? (
              <div className="muted small">
                {o.carrier} · {o.tracking_number}
              </div>
            ) : null}
            {o.return?.tracking_number ? (
              <div className="muted small">
                Coming back: {o.return.carrier} · {o.return.tracking_number}
              </div>
            ) : null}
          </div>
        </div>
      </td>
      <td className="small">
        {a.name}
        <br />
        <span className="muted">
          {[a.line1, a.line2, a.city, a.region, a.postal_code, a.country].filter(Boolean).join(", ")} · {a.phone}
        </span>
      </td>
      <td className="mono">
        {money(o.total)}
        {o.payout ? <div className="muted small">You got {money(o.payout)}</div> : null}
      </td>
      <td className="mono">{new Date(o.created_at).toLocaleDateString("en", { month: "short", day: "numeric" })}</td>
      <td>
        <div className="sc-actions">
          <span className="sc-pill" data-tone={pill.tone}>
            {pill.label}
          </span>
          {o.status === "paid" && !shipping ? (
            <>
              <button type="button" className="lp-btn" data-variant="primary" onClick={() => setShipping(true)}>
                <Icon name="local_shipping" size={18} /> Ship
              </button>
              <button
                type="button"
                className="lp-btn"
                disabled={busy}
                onClick={() => void run(() => api.POST("/shop/orders/{order_id}/cancel", { params: { path }, body: { reason: "Cancelled by the seller" } }))}
              >
                Cancel and refund
              </button>
            </>
          ) : null}
          {shipping ? (
            <form className="sc-inline-form" onSubmit={ship}>
              <label>
                Carrier
                <input value={carrier} onChange={(e) => setCarrier(e.target.value)} maxLength={40} required placeholder="EMS Ethiopia" />
              </label>
              <label>
                Tracking number
                <input value={tracking} onChange={(e) => setTracking(e.target.value)} maxLength={40} required pattern="[A-Za-z0-9._\-]{4,40}" />
              </label>
              <button type="submit" className="lp-btn" data-variant="primary" disabled={busy || carrier.trim().length < 2 || !TRACKING.test(tracking.trim())}>
                Mark shipped
              </button>
              <button type="button" className="lp-btn" onClick={() => setShipping(false)}>
                Back
              </button>
            </form>
          ) : null}
          {o.return?.status === "requested" && !declining ? (
            <>
              <button type="button" className="lp-btn" onClick={() => setDeclining(true)}>
                Decline
              </button>
              <button
                type="button"
                className="lp-btn"
                data-variant="primary"
                disabled={busy}
                onClick={() => void run(() => api.POST("/shop/orders/{order_id}/return/decision", { params: { path }, body: { decision: "approve" } }))}
              >
                Approve
              </button>
            </>
          ) : null}
          {declining ? (
            <form
              className="sc-inline-form"
              onSubmit={(e) => {
                e.preventDefault();
                void run(() => api.POST("/shop/orders/{order_id}/return/decision", { params: { path }, body: { decision: "decline", note: note.trim() } }));
              }}
            >
              <label>
                Note for the buyer
                <input value={note} onChange={(e) => setNote(e.target.value)} maxLength={500} required />
              </label>
              <button type="submit" className="lp-btn" data-variant="primary" disabled={busy || !note.trim()}>
                Decline return
              </button>
              <button type="button" className="lp-btn" onClick={() => setDeclining(false)}>
                Back
              </button>
            </form>
          ) : null}
          {o.return?.status === "shipped_back" ? (
            <button
              type="button"
              className="lp-btn"
              data-variant="primary"
              disabled={busy}
              onClick={() => void run(() => api.POST("/shop/orders/{order_id}/return/received", { params: { path } }))}
            >
              Received: refund buyer
            </button>
          ) : null}
          {error ? (
            <p className="sc-banner" data-tone="bad" role="alert">
              {error}
            </p>
          ) : null}
        </div>
      </td>
    </tr>
  );
}
