import { unwrap, type Schemas } from "@loop/api-client";
import { age, OpsNotice } from "@loop/ui/ops";
import { useCallback, useEffect, useState } from "react";
import { useApi } from "./api";
import { when } from "./format";
import { AdminShell } from "./Shell";

// Commerce oversight (design Admin "Commerce oversight", ADR 0037): seller
// verification and product review. Every product is reviewed before it
// goes on sale; moderators can also take a live product down or suspend a
// seller, which takes all their products off sale. Step-up MFA; audited.
type Product = Schemas["Product"];
type Seller = Schemas["Seller"];
type SellerStatus = Schemas["SellerStatus"];
type Reason = NonNullable<Schemas["ProductDecision"]["reason"]>;
const REASONS: { value: Reason; label: string }[] = [
  { value: "photo", label: "Photo" },
  { value: "description", label: "Description" },
  { value: "prohibited_item", label: "Prohibited item" },
  { value: "counterfeit", label: "Counterfeit" },
  { value: "misleading_price", label: "Misleading price" },
  { value: "other", label: "Other" },
];
type Tab = "products" | "sellers";

const money = (m: { currency: string; minor_units: number }) =>
  `${(m.minor_units / 100).toLocaleString("en", { minimumFractionDigits: 2, maximumFractionDigits: 2 })} ${m.currency}`;

export function ShopPage() {
  const [tab, setTab] = useState<Tab>("products");
  return (
    <AdminShell crumb="Commerce" title="Shop review">
      <div className="ad-shop-tabs" role="tablist" aria-label="Shop review">
        <button type="button" role="tab" className="op-btn" aria-selected={tab === "products"} data-variant={tab === "products" ? "ink" : undefined} onClick={() => setTab("products")}>
          Products in review
        </button>
        <button type="button" role="tab" className="op-btn" aria-selected={tab === "sellers"} data-variant={tab === "sellers" ? "ink" : undefined} onClick={() => setTab("sellers")}>
          Sellers
        </button>
      </div>
      <div role="tabpanel" aria-label={tab === "products" ? "Products in review" : "Sellers"}>{tab === "products" ? <Products /> : <Sellers />}</div>
    </AdminShell>
  );
}

function Products() {
  const api = useApi();
  const [items, setItems] = useState<Product[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const load = useCallback(() => {
    api
      .GET("/admin/shop/products", { params: { query: { limit: 50 } } })
      .then((r) => (setItems(unwrap(r).items), setError(null)))
      .catch((e: Error) => setError(e.message));
  }, [api]);
  useEffect(load, [load]);
  return (
    <>
      {error ? <OpsNotice>Could not load products: {error}</OpsNotice> : null}
      {items && items.length === 0 ? <p className="op-mu">No products waiting for review.</p> : null}
      <ul className="ad-shop-list">
        {(items ?? []).map((p) => (
          <ProductCard key={p.id} product={p} onDone={load} />
        ))}
      </ul>
    </>
  );
}

function ProductCard({ product: p, onDone }: { product: Product; onDone: () => void }) {
  const api = useApi();
  const [reason, setReason] = useState<Reason>("photo");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const decide = async (decision: "approve" | "reject") => {
    setBusy(true);
    try {
      unwrap(
        await api.PUT("/admin/shop/products/{product_id}/decision", {
          params: { path: { product_id: p.id } },
          body: decision === "approve" ? { decision } : { decision, reason },
        }),
      );
      onDone();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <li className="op-card ad-shop-card">
      <div className="ad-shop-photos">
        {p.images.map((img, i) => (
          <a key={img.id} href={img.url} target="_blank" rel="noreferrer">
            <img src={img.url} alt={`${p.title}, photo ${i + 1}`} />
          </a>
        ))}
      </div>
      <div className="ad-shop-body">
        <h3 className="op-h2">{p.title}</h3>
        <p className="op-mu">
          {p.seller_name} · {p.category} · {money(p.price)} · {p.stock.toLocaleString()} in stock · updated {age(p.updated_at)}
        </p>
        {p.description ? <p className="ad-shop-desc">{p.description}</p> : <p className="op-mu">No description.</p>}
        {error ? <OpsNotice>{error}</OpsNotice> : null}
        <div className="op-row" style={{ gap: 8, flexWrap: "wrap" }}>
          <button type="button" className="op-btn" data-variant="ink" disabled={busy} onClick={() => void decide("approve")}>
            Approve
          </button>
          <label className="ad-sort">
            <span className="ad-sr">Reject reason</span>
            <select className="op-input" value={reason} onChange={(e) => setReason(e.target.value as Reason)}>
              {REASONS.map((r) => (
                <option key={r.value} value={r.value}>
                  Reason: {r.label}
                </option>
              ))}
            </select>
          </label>
          <button type="button" className="op-btn" disabled={busy} onClick={() => void decide("reject")}>
            Reject
          </button>
        </div>
      </div>
    </li>
  );
}

const SELLER_STATUSES: SellerStatus[] = ["pending", "approved", "suspended", "rejected"];

function Sellers() {
  const api = useApi();
  const [status, setStatus] = useState<SellerStatus>("pending");
  const [items, setItems] = useState<Seller[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const load = useCallback(() => {
    api
      .GET("/admin/shop/sellers", { params: { query: { status, limit: 100 } } })
      .then((r) => (setItems(unwrap(r).items), setError(null)))
      .catch((e: Error) => setError(e.message));
  }, [api, status]);
  useEffect(load, [load]);
  return (
    <>
      <label className="ad-sort">
        <span className="ad-sr">Seller status</span>
        <select className="op-input" value={status} onChange={(e) => setStatus(e.target.value as SellerStatus)}>
          {SELLER_STATUSES.map((s) => (
            <option key={s} value={s}>
              Status: {s}
            </option>
          ))}
        </select>
      </label>
      {error ? <OpsNotice>Could not load sellers: {error}</OpsNotice> : null}
      {items && items.length === 0 ? <p className="op-mu">No {status} sellers.</p> : null}
      <div className="op-card ad-shop-table" tabIndex={0} role="region" aria-label="Sellers table">
        <table className="op-table">
          <thead>
            <tr>
              <th>Shop</th>
              <th>Country</th>
              <th>Currency</th>
              <th>Applied</th>
              <th>
                <span className="ad-sr">Actions</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {(items ?? []).map((s) => (
              <SellerRow key={s.user_id} seller={s} onDone={load} />
            ))}
          </tbody>
        </table>
      </div>
    </>
  );
}

function SellerRow({ seller: s, onDone }: { seller: Seller; onDone: () => void }) {
  const api = useApi();
  const [note, setNote] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const decide = async (decision: "approve" | "reject" | "suspend") => {
    setBusy(true);
    try {
      unwrap(
        await api.PUT("/admin/shop/sellers/{user_id}/decision", {
          params: { path: { user_id: s.user_id } },
          body: note.trim() ? { decision, note: note.trim() } : { decision },
        }),
      );
      onDone();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };
  const needsNote = !note.trim();
  return (
    <tr>
      <td>
        <strong>{s.name}</strong>
        {s.note ? <div className="op-mu">{s.note}</div> : null}
        {error ? <div style={{ color: "var(--op-bad)" }}>{error}</div> : null}
      </td>
      <td className="op-mono">{s.country}</td>
      <td className="op-mono">{s.currency}</td>
      <td title={when(s.created_at)}>{age(s.created_at)}</td>
      <td>
        <div className="op-row" style={{ gap: 6, flexWrap: "wrap", justifyContent: "flex-end" }}>
          {s.status !== "approved" ? (
            <label>
              <span className="ad-sr">Note for {s.name}</span>
              <input className="op-input" placeholder="Note (to reject or suspend)" value={note} onChange={(e) => setNote(e.target.value)} maxLength={500} />
            </label>
          ) : (
            <label>
              <span className="ad-sr">Suspension note for {s.name}</span>
              <input className="op-input" placeholder="Why suspend" value={note} onChange={(e) => setNote(e.target.value)} maxLength={500} />
            </label>
          )}
          {s.status === "pending" || s.status === "suspended" ? (
            <button type="button" className="op-btn" data-variant="ink" disabled={busy} onClick={() => void decide("approve")}>
              Approve
            </button>
          ) : null}
          {s.status === "pending" ? (
            <button type="button" className="op-btn" disabled={busy || needsNote} onClick={() => void decide("reject")}>
              Reject
            </button>
          ) : null}
          {s.status === "approved" ? (
            <button type="button" className="op-btn" disabled={busy || needsNote} onClick={() => void decide("suspend")}>
              Suspend
            </button>
          ) : null}
        </div>
      </td>
    </tr>
  );
}
