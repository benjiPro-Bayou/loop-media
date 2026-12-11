import { idempotencyKey, unwrap, type Schemas } from "@loop/api-client";
import { OpsLink, OpsNotice, useLocation } from "@loop/ui/ops";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { useApi } from "./api";
import { when } from "./format";
import { AdminShell } from "./Shell";
import { onTabListKeyDown } from "@loop/ui";

// Admin 05 Rules & filters (ADR 0024): automated rules that screen
// captions, comments and direct messages, the keyword lists they match,
// and blocked link domains. "Test a rule" runs sample text through the
// enabled rules. The design's hash-match (CSAM / TVEC) and rate-limit tabs
// wait on open questions OQ-RF1 and OQ-RF2.
type Rule = Schemas["Rule"];
type RuleInput = Schemas["RuleInput"];
type KeywordList = Schemas["KeywordList"];
type Surface = Schemas["RuleSurface"];
type Tab = "rules" | "lists" | "domains";

const SURFACES: { key: Surface; label: string }[] = [
  { key: "caption", label: "Captions" },
  { key: "comment", label: "Comments" },
  { key: "message", label: "Messages" },
];
const ACTION_TEXT: Record<Schemas["RuleAction"], string> = { review: "Send to review", block: "Block" };

function condition(r: Rule): string {
  const where = r.surfaces.map((s) => SURFACES.find((x) => x.key === s)?.label.toLowerCase()).join(", ");
  return r.kind === "keyword" ? `${where} match ${r.list_code}` : `${where} link to a blocked domain`;
}

function inputOf(r: Rule): RuleInput {
  return { name: r.name, enabled: r.enabled, kind: r.kind, surfaces: r.surfaces, action: r.action, ...(r.list_id ? { list_id: r.list_id } : {}) };
}

export function RulesPage() {
  const api = useApi();
  const { query } = useLocation();
  const tab = (["rules", "lists", "domains"].includes(query.get("tab") ?? "") ? query.get("tab") : "rules") as Tab;
  const [overview, setOverview] = useState<Schemas["RuleOverview"] | null>(null);
  const [lists, setLists] = useState<KeywordList[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);

  const load = useCallback(async () => {
    try {
      const [o, l] = await Promise.all([api.GET("/moderation/rules"), api.GET("/moderation/keyword-lists")]);
      setOverview(unwrap(o));
      setLists(unwrap(l).items);
      setError(null);
    } catch (e) {
      setError((e as Error).message);
    }
  }, [api]);
  useEffect(() => {
    void load();
  }, [load]);

  const tabs: { key: Tab; label: string; count?: number }[] = [
    { key: "rules", label: "Automated rules", count: overview?.items.length },
    { key: "lists", label: "Keyword lists", count: overview?.keyword_lists },
    { key: "domains", label: "Blocked domains", count: overview?.blocked_domains },
  ];
  return (
    <AdminShell
      crumb="Trust & Safety"
      title="Rules & filters"
      actions={
        <button type="button" className="op-btn" data-variant="ink" onClick={() => setCreating(true)}>
          <span className="material-symbols-rounded" aria-hidden="true">
            add
          </span>
          New rule
        </button>
      }
    >
      {error ? <OpsNotice>Could not load rules: {error}</OpsNotice> : null}
      <div className="op-row ad-tabs ad-rtabs" role="tablist" onKeyDown={onTabListKeyDown} aria-label="Rules and filters">
        {tabs.map((t) => (
          <OpsLink key={t.key} to={t.key === "rules" ? "/rules" : `/rules?tab=${t.key}`} role="tab" aria-selected={t.key === tab} tabIndex={t.key === tab ? 0 : -1} className="ad-tab">
            {t.label}
            {t.count !== undefined ? <span className="ad-count">{t.count.toLocaleString()}</span> : null}
          </OpsLink>
        ))}
      </div>
      {creating ? (
        <RuleForm
          lists={lists}
          onDone={(saved) => {
            setCreating(false);
            if (saved) void load();
          }}
        />
      ) : null}
      {tab === "rules" ? <RulesTab overview={overview} lists={lists} reload={load} /> : null}
      {tab === "lists" ? <ListsTab lists={lists} reload={load} /> : null}
      {tab === "domains" ? <DomainsTab reload={load} /> : null}
    </AdminShell>
  );
}

function RulesTab({ overview, lists, reload }: { overview: Schemas["RuleOverview"] | null; lists: KeywordList[]; reload: () => Promise<void> }) {
  const api = useApi();
  const [busy, setBusy] = useState<string | null>(null);
  const [editing, setEditing] = useState<Rule | null>(null);
  const [error, setError] = useState<string | null>(null);
  const toggle = async (r: Rule) => {
    setBusy(r.id);
    setError(null);
    try {
      unwrap(await api.PUT("/moderation/rules/{rule_id}", { params: { path: { rule_id: r.id } }, body: { ...inputOf(r), enabled: !r.enabled } }));
      await reload();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(null);
    }
  };
  const list = lists.find((l) => l.id === overview?.items.find((r) => r.list_id)?.list_id) ?? lists[0];
  return (
    <>
      {error ? (
        <p className="op-err" role="alert">
          {error}
        </p>
      ) : null}
      {editing ? (
        <RuleForm
          lists={lists}
          rule={editing}
          onDone={(saved) => {
            setEditing(null);
            if (saved) void reload();
          }}
        />
      ) : null}
      <section className="op-card" aria-label="Automated rules">
        <div className="ad-scroll" tabIndex={0} role="group" aria-label="Table, scrolls sideways on small screens">
          <table className="op-table">
            <thead>
              <tr>
                <th scope="col">On</th>
                <th scope="col">Rule</th>
                <th scope="col">Type</th>
                <th scope="col">Condition</th>
                <th scope="col">Action</th>
                <th scope="col">Hits 24h</th>
                <th scope="col">FP rate</th>
                <th scope="col">
                  <span className="ad-sr">Edit</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {overview?.items.map((r) => (
                <tr key={r.id}>
                  <td>
                    <button
                      type="button"
                      role="switch"
                      aria-checked={r.enabled}
                      aria-label={`${r.name} ${r.enabled ? "on" : "off"}`}
                      className="ad-toggle"
                      disabled={busy === r.id}
                      onClick={() => void toggle(r)}
                    />
                  </td>
                  <td>
                    <strong>{r.name}</strong>
                    <div className="op-mono op-mu">
                      {r.code} · edited {when(r.updated_at)}
                    </div>
                  </td>
                  <td>
                    <span className="op-pill">{r.kind === "keyword" ? "Keyword" : "Link"}</span>
                  </td>
                  <td className="op-mono">{condition(r)}</td>
                  <td>{ACTION_TEXT[r.action]}</td>
                  <td className="op-mono">{r.hits_24h.toLocaleString()}</td>
                  <td className="op-mono">{r.fp_rate === null ? "–" : `${(r.fp_rate * 100).toFixed(1)}%`}</td>
                  <td>
                    <button type="button" className="op-btn" onClick={() => setEditing(r)} aria-label={`Edit ${r.name}`}>
                      Edit
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {overview && overview.items.length === 0 ? <p className="op-empty">No rules yet. Create a keyword list, then a rule that uses it.</p> : null}
      </section>
      <div className="op-grid ad-two">
        {list ? <ListPreview list={list} /> : <section className="op-card op-card-pad op-mu">No keyword lists yet.</section>}
        <RuleTester />
      </div>
    </>
  );
}

function ListPreview({ list }: { list: KeywordList }) {
  const shown = list.terms.slice(0, 6);
  return (
    <section className="op-card op-card-pad" aria-labelledby="kl-h">
      <div className="op-row" style={{ justifyContent: "space-between" }}>
        <h2 id="kl-h" className="op-h2" style={{ margin: 0 }}>
          Keyword list · {list.name}
        </h2>
        <span className="op-mono op-mu">{list.terms.length.toLocaleString()} terms</span>
      </div>
      <ul className="ad-terms">
        {shown.map((t) => (
          <li key={t}>“{t}”</li>
        ))}
        {list.terms.length > shown.length ? <li>+ {(list.terms.length - shown.length).toLocaleString()} more</li> : null}
      </ul>
    </section>
  );
}

function RuleTester() {
  const api = useApi();
  const [text, setText] = useState("");
  const [result, setResult] = useState<Schemas["RuleTestResult"] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const run = async (e: FormEvent) => {
    e.preventDefault();
    if (!text.trim()) return;
    setError(null);
    try {
      setResult(unwrap(await api.POST("/moderation/rule-tests", { body: { text } })));
    } catch (err) {
      setError((err as Error).message);
    }
  };
  return (
    <section className="op-card op-card-pad" aria-labelledby="rt-h">
      <h2 id="rt-h" className="op-h2">
        Test a rule
      </h2>
      <form className="op-row ad-tester" onSubmit={(e) => void run(e)}>
        <input className="op-input op-mono" value={text} maxLength={2000} onChange={(e) => setText(e.target.value)} aria-label="Sample text" placeholder="Paste a caption, comment or message" />
        <button type="submit" className="op-btn" data-variant="ink">
          Run
        </button>
      </form>
      {error ? (
        <p className="op-err" role="alert">
          {error}
        </p>
      ) : null}
      {result ? (
        <p className="ad-testres" role="status">
          {result.matches.length === 0 ? (
            <>No rule matches · allowed</>
          ) : (
            <>
              <span className="material-symbols-rounded ad-testicon" aria-hidden="true">
                error
              </span>
              Matches{" "}
              {result.matches.map((m, i) => (
                <span key={m.rule_id}>
                  {i > 0 ? " and " : ""}
                  <strong>{m.rule}</strong>
                  {m.list ? (
                    <>
                      {" "}
                      (<strong>{m.list}</strong>)
                    </>
                  ) : null}
                </span>
              ))}{" "}
              → {result.action === "block" ? "block" : "send to review"}
            </>
          )}
        </p>
      ) : null}
    </section>
  );
}

function RuleForm({ lists, rule, onDone }: { lists: KeywordList[]; rule?: Rule; onDone: (saved: boolean) => void }) {
  const api = useApi();
  const [name, setName] = useState(rule?.name ?? "");
  const [kind, setKind] = useState<Schemas["RuleKind"]>(rule?.kind ?? "keyword");
  const [listId, setListId] = useState(rule?.list_id ?? lists[0]?.id ?? "");
  const [surfaces, setSurfaces] = useState<Surface[]>(rule?.surfaces ?? ["comment"]);
  const [action, setAction] = useState<Schemas["RuleAction"]>(rule?.action ?? "review");
  const [enabled, setEnabled] = useState(rule?.enabled ?? true);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [key] = useState(idempotencyKey);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!name.trim()) return setError("Give the rule a name.");
    if (surfaces.length === 0) return setError("Pick where the rule applies.");
    if (kind === "keyword" && !listId) return setError("Create a keyword list first.");
    const body: RuleInput = { name: name.trim(), enabled, kind, surfaces, action, ...(kind === "keyword" ? { list_id: listId } : {}) };
    setBusy(true);
    setError(null);
    try {
      if (rule) unwrap(await api.PUT("/moderation/rules/{rule_id}", { params: { path: { rule_id: rule.id } }, body }));
      else unwrap(await api.POST("/moderation/rules", { params: { header: { "Idempotency-Key": key } }, body }));
      onDone(true);
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <section className="op-card op-card-pad" aria-labelledby="rf-h">
      <h2 id="rf-h" className="op-h2">
        {rule ? `Edit ${rule.code}` : "New rule"}
      </h2>
      <form className="ad-actform" onSubmit={(e) => void submit(e)}>
        <label className="op-field">
          Name
          <input className="op-input" value={name} maxLength={80} onChange={(e) => setName(e.target.value)} />
        </label>
        <label className="op-field">
          Type
          <select className="op-input" value={kind} onChange={(e) => setKind(e.target.value as Schemas["RuleKind"])}>
            <option value="keyword">Keyword list</option>
            <option value="link">Link to a blocked domain</option>
          </select>
        </label>
        {kind === "keyword" ? (
          <label className="op-field">
            Keyword list
            <select className="op-input" value={listId} onChange={(e) => setListId(e.target.value)}>
              {lists.map((l) => (
                <option key={l.id} value={l.id}>
                  {l.code} · {l.name}
                </option>
              ))}
            </select>
          </label>
        ) : null}
        <fieldset className="op-field ad-fieldset">
          <legend>Applies to</legend>
          <div className="op-row">
            {SURFACES.map((s) => (
              <label key={s.key} className="ad-check">
                <input
                  type="checkbox"
                  checked={surfaces.includes(s.key)}
                  onChange={(e) => setSurfaces((cur) => (e.target.checked ? [...cur, s.key] : cur.filter((x) => x !== s.key)))}
                />
                {s.label}
              </label>
            ))}
          </div>
        </fieldset>
        <label className="op-field">
          Action
          <small>Block refuses the text. Send to review posts it and files a report for moderators.</small>
          <select className="op-input" value={action} onChange={(e) => setAction(e.target.value as Schemas["RuleAction"])}>
            <option value="review">Send to review</option>
            <option value="block">Block</option>
          </select>
        </label>
        <label className="ad-check">
          <input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} />
          On
        </label>
        {error ? (
          <p className="op-err" role="alert">
            {error}
          </p>
        ) : null}
        <div className="op-row">
          <button type="submit" className="op-btn" data-variant="ink" disabled={busy}>
            {rule ? "Save rule" : "Create rule"}
          </button>
          <button type="button" className="op-btn" onClick={() => onDone(false)}>
            Cancel
          </button>
        </div>
      </form>
    </section>
  );
}

function ListsTab({ lists, reload }: { lists: KeywordList[]; reload: () => Promise<void> }) {
  const [editing, setEditing] = useState<KeywordList | "new" | null>(null);
  return (
    <>
      <div className="op-row">
        <button type="button" className="op-btn" onClick={() => setEditing("new")}>
          New keyword list
        </button>
      </div>
      {editing ? (
        <ListForm
          list={editing === "new" ? undefined : editing}
          onDone={(saved) => {
            setEditing(null);
            if (saved) void reload();
          }}
        />
      ) : null}
      <section className="op-card" aria-label="Keyword lists">
        <div className="ad-scroll" tabIndex={0} role="group" aria-label="Table, scrolls sideways on small screens">
          <table className="op-table">
            <thead>
              <tr>
                <th scope="col">List</th>
                <th scope="col">Terms</th>
                <th scope="col">Updated</th>
                <th scope="col">
                  <span className="ad-sr">Edit</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {lists.map((l) => (
                <tr key={l.id}>
                  <td>
                    <strong>{l.name}</strong>
                    <div className="op-mono op-mu">{l.code}</div>
                  </td>
                  <td className="op-mono">{l.terms.length.toLocaleString()}</td>
                  <td className="op-mono">{when(l.updated_at)}</td>
                  <td>
                    <button type="button" className="op-btn" onClick={() => setEditing(l)} aria-label={`Edit ${l.name}`}>
                      Edit
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {lists.length === 0 ? <p className="op-empty">No keyword lists yet.</p> : null}
      </section>
    </>
  );
}

function ListForm({ list, onDone }: { list?: KeywordList; onDone: (saved: boolean) => void }) {
  const api = useApi();
  const [code, setCode] = useState(list?.code ?? "KW-");
  const [name, setName] = useState(list?.name ?? "");
  const [terms, setTerms] = useState((list?.terms ?? []).join("\n"));
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [key] = useState(idempotencyKey);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const t = terms
      .split("\n")
      .map((x) => x.trim())
      .filter(Boolean);
    setBusy(true);
    setError(null);
    try {
      if (list) unwrap(await api.PUT("/moderation/keyword-lists/{list_id}", { params: { path: { list_id: list.id } }, body: { name: name.trim(), terms: t } }));
      else
        unwrap(
          await api.POST("/moderation/keyword-lists", {
            params: { header: { "Idempotency-Key": key } },
            body: { code: code.trim().toUpperCase(), name: name.trim(), terms: t },
          }),
        );
      onDone(true);
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <section className="op-card op-card-pad" aria-labelledby="lf-h">
      <h2 id="lf-h" className="op-h2">
        {list ? `Edit ${list.code}` : "New keyword list"}
      </h2>
      <form className="ad-actform" onSubmit={(e) => void submit(e)}>
        {list ? null : (
          <label className="op-field">
            Code
            <small>Like KW-SCAM-EN. Capital letters, digits and dashes.</small>
            <input className="op-input op-mono" value={code} maxLength={27} onChange={(e) => setCode(e.target.value)} />
          </label>
        )}
        <label className="op-field">
          Name
          <input className="op-input" value={name} maxLength={80} onChange={(e) => setName(e.target.value)} />
        </label>
        <label className="op-field">
          Terms
          <small>One per line. Matching ignores case; * stands for up to 40 characters.</small>
          <textarea className="op-input ad-note ad-terms-input" value={terms} onChange={(e) => setTerms(e.target.value)} />
        </label>
        {error ? (
          <p className="op-err" role="alert">
            {error}
          </p>
        ) : null}
        <div className="op-row">
          <button type="submit" className="op-btn" data-variant="ink" disabled={busy}>
            {list ? "Save list" : "Create list"}
          </button>
          <button type="button" className="op-btn" onClick={() => onDone(false)}>
            Cancel
          </button>
        </div>
      </form>
    </section>
  );
}

function DomainsTab({ reload }: { reload: () => Promise<void> }) {
  const api = useApi();
  const [q, setQ] = useState("");
  const [search, setSearch] = useState("");
  const [items, setItems] = useState<Schemas["BlockedDomain"][]>([]);
  const [cursor, setCursor] = useState<string | null>(null);
  const [domain, setDomain] = useState("");
  const [reason, setReason] = useState("");
  const [error, setError] = useState<string | null>(null);
  const load = useCallback(
    async (from?: string) => {
      try {
        const page = unwrap(await api.GET("/moderation/blocked-domains", { params: { query: { limit: 50, ...(search ? { q: search } : {}), ...(from ? { cursor: from } : {}) } } }));
        setItems((prev) => (from ? [...prev, ...page.items] : page.items));
        setCursor(page.next_cursor);
      } catch (e) {
        setError((e as Error).message);
      }
    },
    [api, search],
  );
  useEffect(() => {
    void load();
  }, [load]);
  const add = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    try {
      unwrap(await api.PUT("/moderation/blocked-domains/{domain}", { params: { path: { domain: domain.trim() } }, body: { reason: reason.trim() } }));
      setDomain("");
      setReason("");
      await Promise.all([load(), reload()]);
    } catch (err) {
      setError((err as Error).message);
    }
  };
  const remove = async (d: string) => {
    setError(null);
    try {
      const r = await api.DELETE("/moderation/blocked-domains/{domain}", { params: { path: { domain: d } } });
      if (r.error) throw new Error(r.error.detail ?? r.error.title);
      await Promise.all([load(), reload()]);
    } catch (err) {
      setError((err as Error).message);
    }
  };
  return (
    <>
      <div className="op-grid ad-two">
        <form
          className="op-card op-card-pad op-row ad-search"
          role="search"
          onSubmit={(e) => {
            e.preventDefault();
            setSearch(q.trim().toLowerCase());
          }}
        >
          <span className="material-symbols-rounded" aria-hidden="true">
            search
          </span>
          <input className="op-input" value={q} onChange={(e) => setQ(e.target.value)} aria-label="Search domains" placeholder="Search domains" />
        </form>
        <form className="op-card op-card-pad op-row ad-inline" onSubmit={(e) => void add(e)} aria-label="Block a domain">
          <input className="op-input op-mono" value={domain} onChange={(e) => setDomain(e.target.value)} aria-label="Domain" placeholder="example.com" required />
          <input className="op-input" value={reason} maxLength={80} onChange={(e) => setReason(e.target.value)} aria-label="Reason" placeholder="Reason, like Phishing" required />
          <button type="submit" className="op-btn" data-variant="ink">
            Block domain
          </button>
        </form>
      </div>
      {error ? (
        <p className="op-err" role="alert">
          {error}
        </p>
      ) : null}
      <section className="op-card" aria-label="Blocked domains">
        <div className="ad-scroll" tabIndex={0} role="group" aria-label="Table, scrolls sideways on small screens">
          <table className="op-table">
            <thead>
              <tr>
                <th scope="col">Domain</th>
                <th scope="col">Reason</th>
                <th scope="col">Added</th>
                <th scope="col">
                  <span className="ad-sr">Unblock</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {items.map((d) => (
                <tr key={d.id}>
                  <td className="op-mono">{d.domain}</td>
                  <td>{d.reason}</td>
                  <td className="op-mono">{when(d.created_at)}</td>
                  <td>
                    <button type="button" className="op-btn" onClick={() => void remove(d.domain)} aria-label={`Unblock ${d.domain}`}>
                      Unblock
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {items.length === 0 ? <p className="op-empty">{search ? "No blocked domain matches." : "No blocked domains yet."}</p> : null}
        {cursor ? (
          <div className="op-card-pad">
            <button type="button" className="op-btn" onClick={() => void load(cursor)}>
              Load more
            </button>
          </div>
        ) : null}
      </section>
    </>
  );
}
