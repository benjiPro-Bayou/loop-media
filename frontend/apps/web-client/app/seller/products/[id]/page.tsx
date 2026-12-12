"use client";
import { idempotencyKey, ProblemError, unwrap } from "@loop/api-client";
import { Icon, ProblemNotice } from "@loop/ui";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { AppShell } from "@/components/AppShell";
import { useApi } from "@/lib/api";
import { CATEGORY_LABEL, money, parseMoney, statusPill, type Product, type ProductCategory, type Seller } from "@/lib/shop";

// Seller Center product editor (ADR 0037): details, photos, then submit
// for review. Price and stock changes apply at once; changing what buyers
// read or see on a live product sends it back to review.
const CATEGORIES = Object.keys(CATEGORY_LABEL) as ProductCategory[];

function detail(e: Error): string {
  return e instanceof ProblemError ? (e.problem.detail ?? e.message) : e.message;
}

export default function ProductEditorPage() {
  const { id } = useParams<{ id: string }>();
  const isNew = id === "new";
  const router = useRouter();
  const { api, me } = useApi();
  const [seller, setSeller] = useState<Seller | null>(null);
  const [product, setProduct] = useState<Product | null>(null);
  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const [category, setCategory] = useState<ProductCategory>("fashion");
  const [sku, setSku] = useState("");
  const [price, setPrice] = useState("");
  const [stock, setStock] = useState("0");
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState<string | null>(null);
  const [error, setError] = useState<Error | null>(null);
  const fileRef = useRef<HTMLInputElement>(null);

  const fill = (p: Product) => {
    setProduct(p);
    setTitle(p.title);
    setDescription(p.description);
    setCategory(p.category);
    setSku(p.sku ?? "");
    setPrice((p.price.minor_units / 100).toFixed(2));
    setStock(String(p.stock));
  };

  useEffect(() => {
    if (!me) return;
    api
      .GET("/shop/seller")
      .then((r) => setSeller(unwrap(r)))
      .catch((e: Error) => setError(e));
    if (!isNew)
      api
        .GET("/shop/products/{product_id}", { params: { path: { product_id: id } } })
        .then((r) => fill(unwrap(r)))
        .catch((e: Error) => setError(e));
  }, [api, me, id, isNew]);

  const run = async (f: () => Promise<Product>, done: string) => {
    setBusy(true);
    setNote(null);
    try {
      const p = await f();
      fill(p);
      setError(null);
      setNote(done);
      return p;
    } catch (e) {
      setError(e as Error);
      return null;
    } finally {
      setBusy(false);
    }
  };

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    const minor = parseMoney(price);
    const n = Number(stock);
    if (!seller || minor === null || minor < 1 || !Number.isInteger(n) || n < 0) {
      setError(new Error("Enter a price like 2500.00 and a whole number of items in stock."));
      return;
    }
    const fields = { title: title.trim(), description: description.trim(), category, price: { currency: seller.currency, minor_units: minor }, stock: n };
    if (isNew) {
      const p = await run(
        async () =>
          unwrap(
            await api.POST("/shop/seller/products", {
              params: { header: { "Idempotency-Key": idempotencyKey() } },
              body: { ...fields, ...(sku.trim() ? { sku: sku.trim() } : {}) },
            }),
          ),
        "Draft saved. Add photos, then submit it for review.",
      );
      if (p) router.replace(`/seller/products/${p.id}`);
      return;
    }
    await run(
      async () => unwrap(await api.PATCH("/shop/seller/products/{product_id}", { params: { path: { product_id: id } }, body: { ...fields, sku: sku.trim() } })),
      "Saved.",
    );
  };

  const upload = async (file: File) => {
    await run(
      async () =>
        unwrap(
          await api.POST("/shop/seller/products/{product_id}/images", {
            params: { path: { product_id: id }, header: { "Idempotency-Key": idempotencyKey() } },
            body: file as unknown as string,
            bodySerializer: (b: unknown) => b as BodyInit,
            headers: { "Content-Type": file.type || "application/octet-stream" },
          }),
        ),
      "Photo added.",
    );
    if (fileRef.current) fileRef.current.value = "";
  };

  const removeImage = (imageId: string) =>
    run(
      async () =>
        unwrap(
          await api.PATCH("/shop/seller/products/{product_id}", {
            params: { path: { product_id: id } },
            body: { images: (product?.images ?? []).map((i) => i.id).filter((i) => i !== imageId) },
          }),
        ),
      "Photo removed.",
    );

  const submit = () =>
    run(
      async () => unwrap(await api.POST("/shop/seller/products/{product_id}/submit", { params: { path: { product_id: id } } })),
      "Sent for review. It goes on sale once a moderator approves it.",
    );
  const archive = () =>
    run(async () => unwrap(await api.POST("/shop/seller/products/{product_id}/archive", { params: { path: { product_id: id } } })), "Taken off sale.");

  const pill = product ? statusPill(product) : null;
  return (
    <AppShell suffix="Seller Center">
      <div className="an-page">
        <div className="an-head">
          <div>
            <Link href="/seller" className="muted small">
              <Icon name="arrow_back" size={16} /> Products
            </Link>
            <h1 className="live-h1">{isNew ? "Add product" : (product?.title ?? "Product")}</h1>
          </div>
          {pill ? (
            <span className="sc-pill" data-tone={pill.tone}>
              {pill.label}
            </span>
          ) : null}
        </div>
        {note ? (
          <p className="sc-banner" role="status">
            {note}
          </p>
        ) : null}
        {error ? <ProblemNotice title="That didn't work" detail={detail(error)} /> : null}
        <div className="sc-editor">
          <form className="sc-form an-card" onSubmit={save}>
            <label>
              <span>Title</span>
              <input value={title} onChange={(e) => setTitle(e.target.value)} minLength={3} maxLength={120} required />
            </label>
            <label>
              <span>Description</span>
              <textarea value={description} onChange={(e) => setDescription(e.target.value)} maxLength={4000} rows={6} />
            </label>
            <div className="sc-pair">
              <label>
                <span>Category</span>
                <select value={category} onChange={(e) => setCategory(e.target.value as ProductCategory)}>
                  {CATEGORIES.map((c) => (
                    <option key={c} value={c}>
                      {CATEGORY_LABEL[c]}
                    </option>
                  ))}
                </select>
              </label>
              <label>
                <span>SKU (optional)</span>
                <input value={sku} onChange={(e) => setSku(e.target.value)} pattern="[A-Za-z0-9._\-]{1,40}" maxLength={40} />
              </label>
            </div>
            <div className="sc-pair">
              <label>
                <span>Price ({seller?.currency ?? "…"})</span>
                <input value={price} onChange={(e) => setPrice(e.target.value)} inputMode="decimal" placeholder="2500.00" required />
              </label>
              <label>
                <span>In stock</span>
                <input value={stock} onChange={(e) => setStock(e.target.value)} inputMode="numeric" required />
              </label>
            </div>
            <div className="row">
              <button type="submit" className="lp-btn" data-variant="primary" disabled={busy || !seller || product?.status === "removed"}>
                {isNew ? "Save draft" : "Save"}
              </button>
              {product && product.status !== "live" && product.status !== "in_review" && product.status !== "removed" ? (
                <button type="button" className="lp-btn" onClick={submit} disabled={busy}>
                  Submit for review
                </button>
              ) : null}
              {product && product.status !== "archived" && product.status !== "removed" ? (
                <button type="button" className="lp-btn" data-variant="ghost" onClick={archive} disabled={busy}>
                  Take off sale
                </button>
              ) : null}
            </div>
            {product?.status === "live" ? <p className="muted small">Live price: {money(product.price)}. Changing the title, description, category or photos sends it back to review.</p> : null}
          </form>
          <section className="an-card sc-photos" aria-labelledby="photos-h">
            <h2 id="photos-h" className="an-card-h">
              Photos
            </h2>
            {isNew ? (
              <p className="muted">Save the draft first, then add photos.</p>
            ) : (
              <>
                <ul className="sc-photo-list">
                  {(product?.images ?? []).map((img, i) => (
                    <li key={img.id}>
                      <img src={img.url} alt={`Photo ${i + 1}`} />
                      <button type="button" className="round" aria-label={`Remove photo ${i + 1}`} onClick={() => void removeImage(img.id)} disabled={busy}>
                        <Icon name="close" size={18} />
                      </button>
                    </li>
                  ))}
                </ul>
                <label className="lp-btn sc-upload">
                  <Icon name="add_photo_alternate" size={20} /> Add photo
                  <input
                    ref={fileRef}
                    type="file"
                    accept="image/jpeg,image/png"
                    className="sr-only"
                    disabled={busy || (product?.images.length ?? 0) >= 8}
                    onChange={(e) => {
                      const f = e.target.files?.[0];
                      if (f) void upload(f);
                    }}
                  />
                </label>
                <p className="muted small">JPEG or PNG, up to 5 MB, at most 8 photos. The first photo is the one buyers see in the Shop.</p>
              </>
            )}
          </section>
        </div>
      </div>
    </AppShell>
  );
}
