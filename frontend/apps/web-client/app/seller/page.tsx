"use client";
import { ProblemError, unwrap, type Schemas } from "@loop/api-client";
import { Icon, onTabListKeyDown, ProblemNotice } from "@loop/ui";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { AppShell } from "@/components/AppShell";
import { useApi } from "@/lib/api";
import { CATEGORY_LABEL, money, statusPill, type Product, type ProductStatus, type Seller } from "@/lib/shop";

// Seller Center (design "Seller Center products", ADR 0037). Users apply
// to sell here; once a moderator approves them, they list products, which
// go on sale after review. Orders and returns are in /seller/orders.
const TABS: { label: string; status?: ProductStatus }[] = [
  { label: "All" },
  { label: "Live", status: "live" },
  { label: "Drafts", status: "draft" },
  { label: "In review", status: "in_review" },
  { label: "Rejected", status: "rejected" },
  { label: "Archived", status: "archived" },
];

export default function SellerCenterPage() {
  const { api, me } = useApi();
  const [seller, setSeller] = useState<Seller | null | undefined>(undefined);
  const [error, setError] = useState<Error | null>(null);

  const load = useCallback(() => {
    api
      .GET("/shop/seller")
      .then((r) => setSeller(r.response.status === 404 ? null : unwrap(r)))
      .catch((e: Error) => setError(e));
  }, [api]);
  useEffect(() => {
    if (me) load();
  }, [me, load]);

  return (
    <AppShell suffix="Seller Center">
      <div className="an-page">
        {error ? <ProblemNotice title="Could not load your seller account" detail={error.message} /> : null}
        {seller === undefined ? null : seller?.status === "approved" ? <Products seller={seller} /> : <Apply seller={seller} onSaved={setSeller} />}
      </div>
    </AppShell>
  );
}

function Apply({ seller, onSaved }: { seller: Seller | null; onSaved: (s: Seller) => void }) {
  const { api } = useApi();
  const [name, setName] = useState(seller?.name ?? "");
  const [country, setCountry] = useState(seller?.country ?? "ET");
  const [currency, setCurrency] = useState<"USD" | "ETB">((seller?.currency as "USD" | "ETB") ?? "ETB");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<Error | null>(null);
  const editable = !seller || seller.status === "pending" || seller.status === "rejected";

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      onSaved(unwrap(await api.PUT("/shop/seller", { body: { name: name.trim(), country: country.trim().toUpperCase(), currency } })));
      setError(null);
    } catch (err) {
      setError(err as Error);
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <h1 className="live-h1">Sell on Loop</h1>
      {seller?.status === "pending" ? (
        <p className="sc-banner" role="status">
          <Icon name="hourglass_top" size={20} /> Your application is waiting for review. You can still change it below.
        </p>
      ) : seller?.status === "rejected" ? (
        <p className="sc-banner" data-tone="bad" role="status">
          <Icon name="block" size={20} /> Your application was not approved{seller.note ? `: ${seller.note}` : "."} Change it and apply again.
        </p>
      ) : seller?.status === "suspended" ? (
        <p className="sc-banner" data-tone="bad" role="status">
          <Icon name="block" size={20} /> Your seller account is suspended{seller.note ? `: ${seller.note}` : "."} Contact support.
        </p>
      ) : (
        <p className="muted">Open a shop to sell products in Loop&rsquo;s Shop. You must be 18 or older. A moderator checks every application and every product before it goes on sale.</p>
      )}
      {editable ? (
        <form className="sc-form an-card" onSubmit={submit}>
          <label>
            <span>Shop name</span>
            <input value={name} onChange={(e) => setName(e.target.value)} minLength={2} maxLength={60} required />
          </label>
          <label>
            <span>Country you ship from (2 letters)</span>
            <input value={country} onChange={(e) => setCountry(e.target.value)} pattern="[A-Za-z]{2}" maxLength={2} required />
          </label>
          <label>
            <span>Currency you price and get paid in</span>
            <select value={currency} onChange={(e) => setCurrency(e.target.value as "USD" | "ETB")}>
              <option value="ETB">Ethiopian birr (ETB)</option>
              <option value="USD">US dollar (USD)</option>
            </select>
          </label>
          {error ? <ProblemNotice title="Could not save" detail={error instanceof ProblemError ? (error.problem.detail ?? error.message) : error.message} /> : null}
          <div>
            <button type="submit" className="lp-btn" data-variant="primary" disabled={busy}>
              {seller ? "Save application" : "Apply to sell"}
            </button>
          </div>
        </form>
      ) : null}
    </>
  );
}

function Products({ seller }: { seller: Seller }) {
  const { api } = useApi();
  const [tab, setTab] = useState(0);
  const [summary, setSummary] = useState<Schemas["SellerSummary"] | null>(null);
  const [items, setItems] = useState<Product[] | null>(null);
  const [cursor, setCursor] = useState<string | null>(null);
  const [error, setError] = useState<Error | null>(null);
  const status = TABS[tab]?.status;

  useEffect(() => {
    api
      .GET("/shop/seller/summary")
      .then((r) => setSummary(unwrap(r)))
      .catch((e: Error) => setError(e));
  }, [api]);
  const load = useCallback(
    (after: string | null) => {
      api
        .GET("/shop/seller/products", { params: { query: { ...(status ? { status } : {}), ...(after ? { cursor: after } : {}), limit: 50 } } })
        .then((r) => {
          const page = unwrap(r);
          setItems((cur) => (after && cur ? [...cur, ...page.items] : page.items));
          setCursor(page.next_cursor);
        })
        .catch((e: Error) => setError(e));
    },
    [api, status],
  );
  useEffect(() => {
    setItems(null);
    load(null);
  }, [load]);

  return (
    <>
      <div className="an-head">
        <div>
          <p className="muted small">{seller.name} · Products</p>
          <h1 className="live-h1">Products</h1>
        </div>
        <div className="sc-actions">
          <Link href="/seller/orders" className="lp-btn">
            <Icon name="receipt_long" size={20} /> Orders and returns
          </Link>
          <Link href="/seller/products/new" className="lp-btn" data-variant="primary">
            <Icon name="add" size={20} /> Add product
          </Link>
        </div>
      </div>
      <div className="an-kpis">
        <Kpi label="Live" value={summary?.live} />
        <Kpi label="Needs attention" value={summary?.needs_attention} note="Low stock, rejected or removed" bad />
        <Kpi label="Drafts" value={summary?.drafts} />
        <Kpi label="In review" value={summary?.in_review} />
      </div>
      {error ? <ProblemNotice title="Could not load products" detail={error.message} /> : null}
      <div className="an-tabs" role="tablist" onKeyDown={onTabListKeyDown} aria-label="Product states">
        {TABS.map((t, i) => (
          <button key={t.label} type="button" role="tab" aria-selected={i === tab} tabIndex={i === tab ? 0 : -1} className="an-tab" onClick={() => setTab(i)}>
            {t.label}
          </button>
        ))}
      </div>
      <div role="tabpanel" aria-label={TABS[tab]?.label} className="an-card sc-table-wrap">
        {items && items.length === 0 ? <p className="muted">No products here yet.</p> : null}
        {items && items.length > 0 ? (
          <table className="an-table sc-table">
            <thead>
              <tr>
                <th>
                  <span className="sr-only">Photo</span>
                </th>
                <th>Product</th>
                <th>Price</th>
                <th>Stock</th>
                <th>Sold</th>
                <th>Status</th>
              </tr>
            </thead>
            <tbody>
              {items.map((p) => {
                const pill = statusPill(p);
                return (
                  <tr key={p.id}>
                    <td>{p.images[0] ? <img className="sc-thumb" src={p.images[0].url} alt="" /> : <span className="sc-thumb an-thumb" />}</td>
                    <td>
                      <Link href={`/seller/products/${p.id}`} className="sc-title">
                        {p.title}
                      </Link>
                      <div className="muted small">
                        {p.sku ? `SKU ${p.sku} · ` : ""}
                        {CATEGORY_LABEL[p.category]}
                      </div>
                    </td>
                    <td className="mono">{money(p.price)}</td>
                    <td className="mono">{p.stock.toLocaleString("en")}</td>
                    <td className="mono">{p.sold.toLocaleString("en")}</td>
                    <td>
                      <span className="sc-pill" data-tone={pill.tone}>
                        {pill.label}
                      </span>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        ) : null}
        {cursor ? (
          <button type="button" className="lp-btn" onClick={() => load(cursor)}>
            Show more
          </button>
        ) : null}
      </div>
    </>
  );
}

function Kpi({ label, value, note, bad = false }: { label: string; value: number | undefined; note?: string; bad?: boolean }) {
  return (
    <div className="an-kpi">
      <span className="an-kpi-n">{label}</span>
      <span className="an-kpi-v" style={bad && value ? { color: "var(--lp-live)" } : undefined}>
        {value === undefined ? "—" : value.toLocaleString("en")}
      </span>
      {note ? <span className="an-kpi-d">{note}</span> : null}
    </div>
  );
}
