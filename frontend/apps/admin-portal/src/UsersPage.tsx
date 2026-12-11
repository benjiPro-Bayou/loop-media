import { unwrap, type Schemas } from "@loop/api-client";
import { Icon, onTabListKeyDown } from "@loop/ui";
import { navigate, OpsAvatar, OpsLink, OpsNotice, useLocation } from "@loop/ui/ops";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { useApi } from "./api";
import { shortId, STANDING_LABEL, when, type Standing } from "./format";
import { AdminShell } from "./Shell";

// Admin 07 Users: search by handle, name or user ID; filter by standing.
// The design's region, followers, risk and verified/under-18 filters, and
// export, wait for data the platform does not hold (ADR 0022 OQ-U3).
type Row = Schemas["AdminUser"];
const FILTERS: (Standing["status"] | "all")[] = ["all", "restricted", "suspended", "banned"];

export function UsersPage() {
  const api = useApi();
  const { query } = useLocation();
  const q = query.get("q") ?? "";
  const standing = (FILTERS.find((f) => f === query.get("standing")) ?? "all") as (typeof FILTERS)[number];
  const [draft, setDraft] = useState(q);
  const [items, setItems] = useState<Row[]>([]);
  const [cursor, setCursor] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [counts, setCounts] = useState<Schemas["StandingCounts"] | null>(null);

  const load = useCallback(
    async (from?: string) => {
      setLoading(true);
      setError(null);
      try {
        const page = unwrap(
          await api.GET("/admin/users", {
            params: { query: { limit: 50, ...(standing !== "all" ? { standing } : q ? { q } : {}), ...(from ? { cursor: from } : {}) } },
          }),
        );
        setItems((prev) => (from ? [...prev, ...page.items] : page.items));
        setCursor(page.next_cursor);
      } catch (e) {
        setError((e as Error).message);
      } finally {
        setLoading(false);
      }
    },
    [api, q, standing],
  );
  useEffect(() => {
    void load();
  }, [load]);
  useEffect(() => {
    void api.GET("/admin/users/standing-counts").then((r) => r.data && setCounts(r.data));
  }, [api]);
  useEffect(() => setDraft(q), [q]);

  const search = (e: FormEvent) => {
    e.preventDefault();
    const v = draft.trim();
    navigate(v ? `/users?q=${encodeURIComponent(v)}` : "/users");
  };
  const link = (f: (typeof FILTERS)[number]) => (f === "all" ? (q ? `/users?q=${encodeURIComponent(q)}` : "/users") : `/users?standing=${f}`);
  return (
    <AdminShell
      crumb="Manage"
      title="Users"
      actions={
        <form role="search" className="ad-search" onSubmit={search}>
          <Icon name="search" size={18} />
          <label className="ad-sr" htmlFor="user-q">
            Search users
          </label>
          <input id="user-q" className="op-input" placeholder="Handle, name or user ID" value={draft} maxLength={100} onChange={(e) => setDraft(e.target.value)} />
        </form>
      }
    >
      <div className="op-row ad-tabs" role="tablist" onKeyDown={onTabListKeyDown} aria-label="Account standing">
        {FILTERS.map((f) => (
          <OpsLink key={f} to={link(f)} role="tab" aria-selected={f === standing} tabIndex={f === standing ? 0 : -1} className="ad-tab">
            {f === "all" ? "All" : STANDING_LABEL[f]}
            {f !== "all" && counts ? <span className="ad-count">{counts[f].toLocaleString()}</span> : null}
          </OpsLink>
        ))}
      </div>
      {standing !== "all" && q ? <OpsNotice tone="ok">Showing every {STANDING_LABEL[standing].toLowerCase()} account; search applies to All.</OpsNotice> : null}
      {error ? <OpsNotice>Could not load users: {error}</OpsNotice> : null}
      <section className="op-card" aria-label="Users">
        <div className="ad-scroll" tabIndex={0} role="group" aria-label="Table, scrolls sideways on small screens">
          <table className="op-table">
            <thead>
              <tr>
                <th scope="col">User</th>
                <th scope="col">User ID</th>
                <th scope="col">Joined</th>
                <th scope="col">Status</th>
              </tr>
            </thead>
            <tbody>
              {items.map(({ user, standing: st }) => (
                <tr key={user.id} className="ad-rowlink">
                  <td>
                    <div className="op-row ad-who">
                      <OpsAvatar name={user.display_name || user.handle || "?"} />
                      <div>
                        <OpsLink to={`/users/${user.id}`}>{user.handle ? `@${user.handle}` : shortId("U", user.id)}</OpsLink>
                        <div className="op-mu">{user.display_name}</div>
                      </div>
                    </div>
                  </td>
                  <td className="op-mono">{shortId("U", user.id)}</td>
                  <td className="op-mono">{user.created_at ? when(user.created_at) : "—"}</td>
                  <td>
                    <span className="op-pill" data-tone={st ? (st.status === "restricted" ? "warn" : "bad") : "ok"}>
                      {st ? STANDING_LABEL[st.status] : "Active"}
                    </span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {!loading && items.length === 0 && !error ? <p className="op-empty">No users match.</p> : null}
        {loading ? (
          <p className="op-empty" aria-busy="true">
            Loading…
          </p>
        ) : null}
        {cursor && !loading ? (
          <div className="op-row" style={{ padding: 12, justifyContent: "center" }}>
            <button type="button" className="op-btn" onClick={() => void load(cursor)}>
              Load more
            </button>
          </div>
        ) : null}
      </section>
    </AdminShell>
  );
}
