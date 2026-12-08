import { idempotencyKey, unwrap, type Schemas } from "@loop/api-client";
import { rolesOf, useAuth } from "@loop/auth";
import { Icon } from "@loop/ui";
import { OpsNotice, OpsShell } from "@loop/ui/ops";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { useApi } from "./api";
import { buildDraft, type Pair } from "./connectorForm";

// Admin · Integrations · Connectors. The design has no connectors screen,
// so this page follows the admin portal's layout and components (sidebar,
// top bar, cards, tables). Submit, approve, activate and test-call wait for
// their API endpoints.
type Connector = Schemas["Connector"];
type Kind = Schemas["ConnectorKind"];
type Version = Schemas["ConnectorVersion"];

const KINDS: { value: Kind; label: string }[] = [
  { value: "bank", label: "Bank" },
  { value: "mobile_money", label: "Mobile money" },
  { value: "sms", label: "SMS" },
  { value: "kyc", label: "KYC" },
];
const kindLabel = (k: Kind) => KINDS.find((x) => x.value === k)?.label ?? k;

export function ConnectorsPage() {
  const api = useApi();
  const { user, signOut } = useAuth();
  const [items, setItems] = useState<Connector[]>([]);
  const [cursor, setCursor] = useState<string | null | undefined>(undefined);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [panel, setPanel] = useState<{ kind: "new" } | { kind: "version"; connector: Connector } | null>(null);
  const [saved, setSaved] = useState<Record<string, Version>>({});

  const load = useCallback(
    async (from?: string) => {
      setLoading(true);
      setError(null);
      try {
        const page = unwrap(await api.GET("/admin/connectors", { params: { query: { limit: 25, ...(from ? { cursor: from } : {}) } } }));
        setItems((prev) => (from ? [...prev, ...page.items] : page.items));
        setCursor(page.next_cursor);
      } catch (e) {
        setError((e as Error).message);
      } finally {
        setLoading(false);
      }
    },
    [api],
  );
  useEffect(() => {
    void load();
  }, [load]);

  const name = (user?.profile.preferred_username as string | undefined) ?? "admin";
  return (
    <OpsShell
      product="ADMIN"
      productLabel="Admin · Platform"
      nav={[{ section: "Integrations", items: [{ href: "/", icon: "cable", label: "Connectors", current: true }] }]}
      crumb="Integrations"
      title="Connectors"
      user={rolesOf(user).includes("admin") ? name : undefined}
      onSignOut={() => void signOut()}
      actions={
        <button type="button" className="op-btn" data-variant="ink" onClick={() => setPanel({ kind: "new" })}>
          <Icon name="add" size={16} />
          New connector
        </button>
      }
    >
      {error ? <OpsNotice>Could not load connectors: {error}</OpsNotice> : null}
      <div className="op-grid" style={{ gridTemplateColumns: panel ? "1fr 380px" : "1fr", alignItems: "start" }}>
        <section className="op-card" aria-labelledby="list-h">
          <div className="op-row" style={{ padding: "12px 16px", justifyContent: "space-between" }}>
            <h2 id="list-h" className="op-h2">
              Connector instances
            </h2>
            <span className="op-mono op-mu">{items.length} shown</span>
          </div>
          <table className="op-table">
            <thead>
              <tr>
                <th>Name</th>
                <th>Kind</th>
                <th>Active version</th>
                <th>Latest draft</th>
                <th>Created</th>
                <th aria-label="Actions" />
              </tr>
            </thead>
            <tbody>
              {items.map((c) => (
                <tr key={c.id}>
                  <td>
                    <div style={{ fontWeight: 600 }}>{c.name}</div>
                    <div className="op-mono op-mu" style={{ fontSize: 10.5 }}>
                      {c.id}
                    </div>
                  </td>
                  <td className="op-mu">{kindLabel(c.kind)}</td>
                  <td>{c.active_version == null ? <span className="op-pill">None</span> : <span className="op-pill" data-tone="ok">v{c.active_version}</span>}</td>
                  <td>{saved[c.id] ? <span className="op-pill" data-tone="warn">v{saved[c.id]!.number} draft</span> : <span className="op-mu">—</span>}</td>
                  <td className="op-mono op-mu">{new Date(c.created_at).toLocaleString()}</td>
                  <td style={{ textAlign: "right" }}>
                    <button type="button" className="op-btn" onClick={() => setPanel({ kind: "version", connector: c })}>
                      Add draft version
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {!items.length && !loading ? <div className="op-empty">No connectors yet. Create one to start.</div> : null}
          {cursor ? (
            <div className="op-row" style={{ padding: 12, justifyContent: "center" }}>
              <button type="button" className="op-btn" onClick={() => void load(cursor)} disabled={loading}>
                Load more
              </button>
            </div>
          ) : null}
        </section>
        {panel?.kind === "new" ? (
          <NewConnector
            onClose={() => setPanel(null)}
            onCreated={(c) => {
              setItems((prev) => [c, ...prev]);
              setPanel({ kind: "version", connector: c });
            }}
          />
        ) : null}
        {panel?.kind === "version" ? (
          <NewVersion
            key={panel.connector.id}
            connector={panel.connector}
            onClose={() => setPanel(null)}
            onSaved={(v) => setSaved((s) => ({ ...s, [v.connector_id]: v }))}
          />
        ) : null}
      </div>
    </OpsShell>
  );
}

function Panel({ title, onClose, children }: { title: string; onClose: () => void; children: React.ReactNode }) {
  return (
    <section className="op-card op-card-pad" aria-label={title}>
      <div className="op-row">
        <h2 className="op-h2 op-grow">{title}</h2>
        <button type="button" className="op-btn" onClick={onClose} aria-label="Close" style={{ width: 34, padding: 0 }}>
          <Icon name="close" size={16} />
        </button>
      </div>
      {children}
    </section>
  );
}

function NewConnector({ onClose, onCreated }: { onClose: () => void; onCreated: (c: Connector) => void }) {
  const api = useApi();
  const [name, setName] = useState("");
  const [kind, setKind] = useState<Kind>("bank");
  // One key per logical request, so a retry after a timeout is not a duplicate.
  const [key, setKey] = useState(idempotencyKey);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const c = unwrap(await api.POST("/admin/connectors", { params: { header: { "Idempotency-Key": key } }, body: { name: name.trim(), kind } }));
      setKey(idempotencyKey());
      onCreated(c);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <Panel title="New connector" onClose={onClose}>
      <form onSubmit={(e) => void submit(e)} className="op-grid">
        <label className="op-field">
          Name
          <input className="op-input" required maxLength={120} value={name} onChange={(e) => setName(e.target.value)} placeholder="Bank A payouts" />
        </label>
        <label className="op-field">
          Kind
          <select className="op-input" value={kind} onChange={(e) => setKind(e.target.value as Kind)}>
            {KINDS.map((k) => (
              <option key={k.value} value={k.value}>
                {k.label}
              </option>
            ))}
          </select>
        </label>
        {error ? <OpsNotice>{error}</OpsNotice> : null}
        <button type="submit" className="op-btn" data-variant="ink" disabled={busy || !name.trim()}>
          Create connector
        </button>
        <p className="op-mu" style={{ margin: 0, fontSize: 12.5 }}>
          A new connector has no active version until a draft is approved.
        </p>
      </form>
    </Panel>
  );
}

function PairRows({ label, hint, rows, setRows, errors, prefix, keyPh, valuePh }: {
  label: string;
  hint: string;
  rows: Pair[];
  setRows: (r: Pair[]) => void;
  errors: Record<string, string>;
  prefix: string;
  keyPh: string;
  valuePh: string;
}) {
  return (
    <fieldset className="op-field" style={{ border: 0, padding: 0, margin: 0 }}>
      <legend style={{ padding: 0, marginBottom: 6 }}>
        {label} <small>{hint}</small>
      </legend>
      {rows.map((r, i) => (
        <div key={i} className="op-grid" style={{ gap: 4 }}>
          <div className="op-row" style={{ gap: 6 }}>
            <input className="op-input" style={{ width: "38%" }} aria-label={`${label} ${i + 1} name`} placeholder={keyPh} value={r.key} aria-invalid={!!errors[`${prefix}.${i}`]} onChange={(e) => setRows(rows.map((x, j) => (j === i ? { ...x, key: e.target.value } : x)))} />
            <input className="op-input op-grow" aria-label={`${label} ${i + 1} value`} placeholder={valuePh} value={r.value} aria-invalid={!!errors[`${prefix}.${i}`]} onChange={(e) => setRows(rows.map((x, j) => (j === i ? { ...x, value: e.target.value } : x)))} />
          </div>
          {errors[`${prefix}.${i}`] ? <span className="op-err">{errors[`${prefix}.${i}`]}</span> : null}
        </div>
      ))}
      <button type="button" className="op-btn" style={{ alignSelf: "start", height: 28 }} onClick={() => setRows([...rows, { key: "", value: "" }])}>
        <Icon name="add" size={14} /> Add row
      </button>
    </fieldset>
  );
}

function NewVersion({ connector, onClose, onSaved }: { connector: Connector; onClose: () => void; onSaved: (v: Version) => void }) {
  const api = useApi();
  const [baseUrl, setBaseUrl] = useState("");
  const [settings, setSettings] = useState<Pair[]>([{ key: "", value: "" }]);
  const [secretRefs, setSecretRefs] = useState<Pair[]>([{ key: "", value: "" }]);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [key, setKey] = useState(idempotencyKey);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [version, setVersion] = useState<Version | null>(null);

  async function submit(e: FormEvent) {
    e.preventDefault();
    const { body, errors: errs } = buildDraft({ baseUrl, settings, secretRefs });
    setErrors(errs);
    if (!body) return;
    setBusy(true);
    setError(null);
    try {
      const v = unwrap(
        await api.POST("/admin/connectors/{connector_id}/versions", {
          params: { path: { connector_id: connector.id }, header: { "Idempotency-Key": key } },
          body,
        }),
      );
      setKey(idempotencyKey());
      setVersion(v);
      onSaved(v);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <Panel title={`Draft version · ${connector.name}`} onClose={onClose}>
      <form onSubmit={(e) => void submit(e)} className="op-grid" noValidate>
        <label className="op-field">
          Base URL
          <input className="op-input" value={baseUrl} onChange={(e) => setBaseUrl(e.target.value)} placeholder="https://sandbox.bank-a.example/api" aria-invalid={!!errors.base_url} />
          {errors.base_url ? <span className="op-err">{errors.base_url}</span> : null}
        </label>
        <PairRows label="Settings" hint="non-secret values only" rows={settings} setRows={setSettings} errors={errors} prefix="settings" keyPh="timeout_seconds" valuePh="20" />
        <PairRows label="Secret references" hint="Vault paths, never values" rows={secretRefs} setRows={setSecretRefs} errors={errors} prefix="secret_refs" keyPh="oauth_client" valuePh="vault:kv/connectors/bank-a#client_secret" />
        {error ? <OpsNotice>{error}</OpsNotice> : null}
        {version ? (
          <OpsNotice tone="ok">
            Saved version {version.number} as a draft. Submitting it for approval comes with the approval workflow.
          </OpsNotice>
        ) : null}
        <button type="submit" className="op-btn" data-variant="ink" disabled={busy}>
          Save draft
        </button>
      </form>
    </Panel>
  );
}
