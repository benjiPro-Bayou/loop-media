import { idempotencyKey, unwrap, type Schemas } from "@loop/api-client";
import { OpsLink, OpsNotice, useLocation } from "@loop/ui/ops";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { useApi } from "./api";
import { when } from "./format";
import { AdminShell } from "./Shell";
import { setWellness, wellnessOn } from "./wellness";
import { onTabListKeyDown } from "@loop/ui";

// Admin 13 Roles & access (ADR 0026): what each staff role can do, who
// holds which role, access requests for sensitive roles (admin, finance)
// that need a second admin, and the sign-in policy. Roles live in
// Keycloak; core-api changes them with a service account. The design's
// custom roles ("New role"), SAML SSO, hardware keys and IP allow-list
// wait on open questions OQ-RO1..RO3.
type Role = Schemas["StaffRole"];
type Member = Schemas["StaffMember"];
type AccessRequest = Schemas["AccessRequest"];
type Tab = "matrix" | "staff" | "requests" | "security";

export const ROLE_LABEL: Record<Role, string> = {
  admin: "Admin",
  moderator: "Moderator",
  support: "Support agent",
  finance: "Finance",
  ads: "Ads ops",
  staff: "Staff",
};
const ROLES = Object.keys(ROLE_LABEL) as Role[];
const LEVEL: Record<Schemas["RoleLevel"], { icon: string; text: string }> = {
  full: { icon: "check_circle", text: "Full access" },
  scoped: { icon: "contrast", text: "Scoped" },
  none: { icon: "remove", text: "No access" },
};

export function RolesPage() {
  const api = useApi();
  const { query } = useLocation();
  const tab = (["staff", "requests", "security"].includes(query.get("tab") ?? "") ? query.get("tab") : "matrix") as Tab;
  const [matrix, setMatrix] = useState<Schemas["RoleMatrix"] | null>(null);
  const [pending, setPending] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [inviting, setInviting] = useState(false);

  const load = useCallback(async () => {
    try {
      const [m, s] = await Promise.all([api.GET("/admin/roles"), api.GET("/admin/security")]);
      setMatrix(unwrap(m));
      setPending(unwrap(s).pending_requests);
      setError(null);
    } catch (e) {
      setError((e as Error).message);
    }
  }, [api]);
  useEffect(() => {
    void load();
  }, [load]);

  const tabs: { key: Tab; label: string; count?: number | null }[] = [
    { key: "matrix", label: "Permission matrix" },
    { key: "staff", label: "Staff" },
    { key: "requests", label: "Access requests", count: pending },
    { key: "security", label: "SSO & security" },
  ];
  return (
    <AdminShell
      crumb="Platform"
      title="Roles & access"
      actions={
        <button type="button" className="op-btn" data-variant="ink" onClick={() => setInviting(true)}>
          <span className="material-symbols-rounded" aria-hidden="true">
            person_add
          </span>
          Grant a role
        </button>
      }
    >
      {error ? <OpsNotice>Could not load roles: {error}</OpsNotice> : null}
      <div className="op-row ad-tabs" role="tablist" onKeyDown={onTabListKeyDown} aria-label="Roles and access">
        {tabs.map((t) => (
          <OpsLink key={t.key} to={t.key === "matrix" ? "/roles" : `/roles?tab=${t.key}`} role="tab" aria-selected={t.key === tab} tabIndex={t.key === tab ? 0 : -1} className="ad-tab">
            {t.label}
            {t.count != null ? <span className="ad-count">{t.count.toLocaleString()}</span> : null}
          </OpsLink>
        ))}
      </div>
      {inviting ? (
        <GrantForm
          onDone={(saved) => {
            setInviting(false);
            if (saved) void load();
          }}
        />
      ) : null}
      {tab === "matrix" ? <MatrixTab matrix={matrix} /> : null}
      {tab === "staff" ? <StaffTab reload={load} /> : null}
      {tab === "requests" ? <RequestsTab reload={load} /> : null}
      {tab === "security" ? <SecurityTab /> : null}
    </AdminShell>
  );
}

function MatrixTab({ matrix }: { matrix: Schemas["RoleMatrix"] | null }) {
  return (
    <>
      <section className="op-card" aria-label="Permission matrix">
        <div className="ad-scroll" tabIndex={0} role="group" aria-label="Table, scrolls sideways on small screens">
          <table className="op-table ad-matrix">
            <thead>
              <tr>
                <th scope="col">Role</th>
                {matrix?.permissions.map((p) => (
                  <th key={p.key} scope="col" title={p.note || undefined}>
                    {p.label}
                  </th>
                ))}
                <th scope="col">Members</th>
              </tr>
            </thead>
            <tbody>
              {matrix?.roles.map((r) => (
                <tr key={r.role}>
                  <th scope="row" style={{ textAlign: "left" }}>
                    <strong>{ROLE_LABEL[r.role]}</strong>
                    {r.sensitive ? (
                      <span className="op-pill" data-tone="warn" style={{ marginLeft: 6 }}>
                        2nd admin
                      </span>
                    ) : null}
                    <span className="op-mu" style={{ fontSize: 11.5 }}>
                      {r.description}
                    </span>
                  </th>
                  {matrix.permissions.map((p) => {
                    const lv = LEVEL[r.levels[p.key] ?? "none"];
                    return (
                      <td key={p.key} className="ad-rlv">
                        <span className={`material-symbols-rounded ad-rlv-${r.levels[p.key] ?? "none"}`} role="img" aria-label={`${p.label}: ${lv.text}`}>
                          {lv.icon}
                        </span>
                      </td>
                    );
                  })}
                  <td className="op-mono" style={{ textAlign: "right" }}>
                    {r.members.toLocaleString()}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <div className="ad-legend">
          {(["full", "scoped", "none"] as const).map((k) => (
            <span key={k}>
              <span className={`material-symbols-rounded ad-rlv-${k}`} aria-hidden="true" style={{ fontSize: 16 }}>
                {LEVEL[k].icon}
              </span>
              {k === "scoped" ? "Scoped (needs a second person, or limited)" : LEVEL[k].text}
            </span>
          ))}
        </div>
      </section>
      {matrix ? (
        <ul className="op-mu" style={{ fontSize: 12.5, margin: "4px 0 0", paddingLeft: 18 }}>
          {matrix.permissions
            .filter((p) => p.note)
            .map((p) => (
              <li key={p.key}>
                {p.label}: {p.note}
              </li>
            ))}
        </ul>
      ) : null}
    </>
  );
}

function StaffTab({ reload }: { reload: () => Promise<void> }) {
  const api = useApi();
  const [q, setQ] = useState("");
  const [role, setRole] = useState<Role | "">("");
  const [items, setItems] = useState<Member[]>([]);
  const [cursor, setCursor] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [removing, setRemoving] = useState<{ m: Member; role: Role } | null>(null);

  const fetchPage = useCallback(
    async (after: string | null) => {
      try {
        const page = unwrap(
          await api.GET("/admin/staff", { params: { query: { ...(q.trim() ? { q: q.trim() } : {}), ...(role ? { role } : {}), ...(after ? { cursor: after } : {}) } } }),
        );
        setItems((prev) => (after ? [...prev, ...page.items] : page.items));
        setCursor(page.next_cursor);
        setError(null);
      } catch (e) {
        setError((e as Error).message);
      }
    },
    [api, q, role],
  );
  useEffect(() => {
    const t = setTimeout(() => void fetchPage(null), 250);
    return () => clearTimeout(t);
  }, [fetchPage]);

  return (
    <>
      <div className="op-row" style={{ gap: 8, flexWrap: "wrap" }}>
        <input className="op-input" style={{ maxWidth: 280 }} value={q} maxLength={100} onChange={(e) => setQ(e.target.value)} aria-label="Search staff" placeholder="Search username or email" />
        <select className="op-input" style={{ maxWidth: 200 }} value={role} onChange={(e) => setRole(e.target.value as Role | "")} aria-label="Filter by role">
          <option value="">All roles</option>
          {ROLES.map((r) => (
            <option key={r} value={r}>
              {ROLE_LABEL[r]}
            </option>
          ))}
        </select>
      </div>
      {error ? (
        <p className="op-err" role="alert">
          {error}
        </p>
      ) : null}
      {removing ? (
        <RemoveForm
          member={removing.m}
          role={removing.role}
          onDone={(saved) => {
            setRemoving(null);
            if (saved) {
              void fetchPage(null);
              void reload();
            }
          }}
        />
      ) : null}
      <section className="op-card" aria-label="Staff">
        <div className="ad-scroll" tabIndex={0} role="group" aria-label="Table, scrolls sideways on small screens">
          <table className="op-table">
            <thead>
              <tr>
                <th scope="col">Person</th>
                <th scope="col">Roles</th>
                <th scope="col">OTP app</th>
                <th scope="col">Account</th>
              </tr>
            </thead>
            <tbody>
              {items.map((m) => (
                <tr key={m.id}>
                  <td>
                    <strong>{m.username}</strong>
                    <div className="op-mu">{m.email}</div>
                  </td>
                  <td>
                    <div className="ad-roles">
                      {m.roles.map((r) => (
                        <button
                          key={r}
                          type="button"
                          className="op-pill"
                          style={{ border: 0, cursor: "pointer" }}
                          onClick={() => setRemoving({ m, role: r })}
                          aria-label={`Remove ${ROLE_LABEL[r]} from ${m.username}`}
                          title="Remove this role"
                        >
                          {ROLE_LABEL[r]}
                          <span className="material-symbols-rounded" aria-hidden="true" style={{ fontSize: 14 }}>
                            close
                          </span>
                        </button>
                      ))}
                    </div>
                  </td>
                  <td>{m.otp ? <span className="op-pill" data-tone="ok">Enrolled</span> : <span className="op-pill" data-tone="warn">At next sign-in</span>}</td>
                  <td className="op-mono op-mu">
                    {m.enabled ? "Active" : "Disabled"} · since {when(m.created_at)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {items.length === 0 && !error ? <p className="op-empty">No staff match.</p> : null}
      </section>
      {cursor ? (
        <button type="button" className="op-btn" onClick={() => void fetchPage(cursor)}>
          Load more
        </button>
      ) : null}
    </>
  );
}

function RequestsTab({ reload }: { reload: () => Promise<void> }) {
  const api = useApi();
  const [status, setStatus] = useState<AccessRequest["status"]>("pending");
  const [items, setItems] = useState<AccessRequest[]>([]);
  const [cursor, setCursor] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState<string | null>(null);

  const fetchPage = useCallback(
    async (after: string | null) => {
      try {
        const page = unwrap(await api.GET("/admin/access-requests", { params: { query: { status, ...(after ? { cursor: after } : {}) } } }));
        setItems((prev) => (after ? [...prev, ...page.items] : page.items));
        setCursor(page.next_cursor);
        setError(null);
      } catch (e) {
        setError((e as Error).message);
      }
    },
    [api, status],
  );
  useEffect(() => {
    void fetchPage(null);
  }, [fetchPage]);

  const decide = async (r: AccessRequest, decision: "approve" | "reject") => {
    setBusy(r.id);
    setError(null);
    try {
      unwrap(await api.POST("/admin/access-requests/{request_id}/decision", { params: { path: { request_id: r.id } }, body: { decision } }));
      await Promise.all([fetchPage(null), reload()]);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(null);
    }
  };

  return (
    <>
      <div className="op-row" style={{ gap: 6 }} role="radiogroup" aria-label="Request status">
        {(["pending", "approved", "rejected"] as const).map((s) => (
          <button key={s} type="button" role="radio" aria-checked={s === status} className="ad-tab" aria-selected={s === status} onClick={() => setStatus(s)}>
            {s[0]!.toUpperCase() + s.slice(1)}
          </button>
        ))}
      </div>
      <p className="op-mu" style={{ fontSize: 12.5, margin: 0 }}>
        Admin and finance grants wait here for a second administrator. The admin who asked, and the person the role is for, cannot approve.
      </p>
      {error ? (
        <p className="op-err" role="alert">
          {error}
        </p>
      ) : null}
      <section className="op-card" aria-label="Access requests">
        <div className="ad-scroll" tabIndex={0} role="group" aria-label="Table, scrolls sideways on small screens">
          <table className="op-table">
            <thead>
              <tr>
                <th scope="col">Person</th>
                <th scope="col">Role</th>
                <th scope="col">Reason</th>
                <th scope="col">Asked</th>
                <th scope="col">{status === "pending" ? <span className="ad-sr">Decide</span> : "Decision"}</th>
              </tr>
            </thead>
            <tbody>
              {items.map((r) => (
                <tr key={r.id}>
                  <td>
                    <strong>{r.username}</strong>
                  </td>
                  <td>
                    <span className="op-pill" data-tone="warn">
                      {ROLE_LABEL[r.role]}
                    </span>
                  </td>
                  <td>{r.reason}</td>
                  <td className="op-mono op-mu">{when(r.created_at)}</td>
                  <td>
                    {r.status === "pending" ? (
                      <div className="op-row" style={{ gap: 6 }}>
                        <button type="button" className="op-btn" data-variant="ink" disabled={busy === r.id} onClick={() => void decide(r, "approve")} aria-label={`Approve ${ROLE_LABEL[r.role]} for ${r.username}`}>
                          Approve
                        </button>
                        <button type="button" className="op-btn" disabled={busy === r.id} onClick={() => void decide(r, "reject")} aria-label={`Reject ${ROLE_LABEL[r.role]} for ${r.username}`}>
                          Reject
                        </button>
                      </div>
                    ) : (
                      <span className="op-mono op-mu">
                        {r.status} {r.decided_at ? when(r.decided_at) : ""}
                        {r.decision_note ? ` · ${r.decision_note}` : ""}
                      </span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {items.length === 0 && !error ? <p className="op-empty">No {status} requests.</p> : null}
      </section>
      {cursor ? (
        <button type="button" className="op-btn" onClick={() => void fetchPage(cursor)}>
          Load more
        </button>
      ) : null}
    </>
  );
}

const dur = (s: number) => (s >= 3600 && s % 3600 === 0 ? `${s / 3600} h` : `${Math.round(s / 60)} min`);

function SecurityTab() {
  const api = useApi();
  const [sec, setSec] = useState<Schemas["SecuritySettings"] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [wellness, setW] = useState(wellnessOn);
  useEffect(() => {
    api
      .GET("/admin/security")
      .then((r) => setSec(unwrap(r)))
      .catch((e: Error) => setError(e.message));
  }, [api]);
  return (
    <>
      {error ? (
        <p className="op-err" role="alert">
          {error}
        </p>
      ) : null}
      <div className="op-grid ad-three">
        <section className="op-card op-card-pad" aria-labelledby="sso-h">
          <h2 id="sso-h" className="op-h2" style={{ margin: 0 }}>
            Single sign-on
          </h2>
          <div className="op-mu" style={{ fontSize: 13, marginTop: 4 }}>
            Keycloak OIDC · every portal and the API
          </div>
          {sec ? (
            <dl className="ad-rkv">
              <dt>Step-up MFA</dt>
              <dd>{sec.step_up_for_staff ? `OTP within ${dur(sec.step_up_max_age_seconds)} for staff actions` : "Off"}</dd>
              <dt>Staff without OTP</dt>
              <dd>{sec.staff_without_otp === 0 ? "None" : `${sec.staff_without_otp} (enrol at next sign-in)`}</dd>
              <dt>Password policy</dt>
              <dd className="op-mono">{sec.password_policy || "Keycloak default"}</dd>
              <dt>Brute-force lockout</dt>
              <dd>{sec.brute_force_protected ? `On, after ${sec.failure_factor} failures` : "Off"}</dd>
            </dl>
          ) : null}
        </section>
        <section className="op-card op-card-pad" aria-labelledby="sess-h">
          <h2 id="sess-h" className="op-h2" style={{ margin: 0 }}>
            Session policy
          </h2>
          <div className="op-mu" style={{ fontSize: 13, marginTop: 4 }}>
            Set in Keycloak; read-only here
          </div>
          {sec ? (
            <dl className="ad-rkv">
              <dt>Idle timeout</dt>
              <dd>{dur(sec.session_idle_seconds)}</dd>
              <dt>Longest session</dt>
              <dd>{dur(sec.session_max_seconds)}</dd>
              <dt>Access token</dt>
              <dd>{dur(sec.access_token_seconds)}</dd>
              <dt>Refresh tokens</dt>
              <dd>{sec.refresh_token_rotates ? "Single use, rotated" : "Reusable"}</dd>
              <dt>Self sign-up</dt>
              <dd>{sec.registration_allowed ? "On (apps only; staff roles are granted here)" : "Off"}</dd>
            </dl>
          ) : null}
        </section>
        <section className="op-card op-card-pad" aria-labelledby="well-h">
          <h2 id="well-h" className="op-h2" style={{ margin: 0 }}>
            Wellness safeguards
          </h2>
          <div className="op-mu" style={{ fontSize: 13, marginTop: 4 }}>
            For moderators reviewing graphic content
          </div>
          <div className="ad-setrow">
            <span id="well-l">Grayscale + blur by default</span>
            <button
              type="button"
              role="switch"
              aria-checked={wellness}
              aria-labelledby="well-l"
              className="ad-toggle"
              onClick={() => {
                setWellness(!wellness);
                setW(!wellness);
              }}
            />
          </div>
          <p className="op-mu" style={{ fontSize: 12.5, margin: "8px 0 0" }}>
            Videos stay blurred until hovered or focused. On for everyone by default; this switch applies to this browser.
          </p>
        </section>
      </div>
    </>
  );
}

function GrantForm({ onDone }: { onDone: (saved: boolean) => void }) {
  const api = useApi();
  const [username, setUsername] = useState("");
  const [role, setRole] = useState<Role>("moderator");
  const [reason, setReason] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [result, setResult] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [key, setKey] = useState(idempotencyKey);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!username.trim()) return setError("Enter the person's username.");
    if (!reason.trim()) return setError("Give a reason; it goes in the audit trail.");
    setBusy(true);
    setError(null);
    try {
      const r = unwrap(await api.POST("/admin/role-grants", { params: { header: { "Idempotency-Key": key } }, body: { username: username.trim(), role, reason: reason.trim() } }));
      setResult(
        r.status === "pending"
          ? `${ROLE_LABEL[role]} for ${username.trim()} is waiting for a second administrator.`
          : `${username.trim()} now has ${ROLE_LABEL[role]}. Without an OTP app, they enrol one at the next sign-in.`,
      );
      setKey(idempotencyKey());
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <section className="op-card op-card-pad" aria-labelledby="gr-h">
      <h2 id="gr-h" className="op-h2">
        Grant a role
      </h2>
      {result ? (
        <>
          <p role="status">{result}</p>
          <button type="button" className="op-btn" onClick={() => onDone(true)}>
            Done
          </button>
        </>
      ) : (
        <form className="ad-actform" onSubmit={(e) => void submit(e)}>
          <label className="op-field">
            Username
            <input className="op-input" value={username} maxLength={255} autoComplete="off" onChange={(e) => setUsername(e.target.value)} />
          </label>
          <label className="op-field">
            Role
            <select className="op-input" value={role} onChange={(e) => setRole(e.target.value as Role)}>
              {ROLES.map((r) => (
                <option key={r} value={r}>
                  {ROLE_LABEL[r]}
                  {r === "admin" || r === "finance" ? " (needs a second admin)" : ""}
                </option>
              ))}
            </select>
          </label>
          <label className="op-field">
            Reason
            <input className="op-input" value={reason} maxLength={200} onChange={(e) => setReason(e.target.value)} />
          </label>
          {error ? (
            <p className="op-err" role="alert">
              {error}
            </p>
          ) : null}
          <div className="op-row" style={{ gap: 8 }}>
            <button type="submit" className="op-btn" data-variant="ink" disabled={busy}>
              Grant
            </button>
            <button type="button" className="op-btn" onClick={() => onDone(false)}>
              Cancel
            </button>
          </div>
        </form>
      )}
    </section>
  );
}

function RemoveForm({ member, role, onDone }: { member: Member; role: Role; onDone: (saved: boolean) => void }) {
  const api = useApi();
  const [reason, setReason] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!reason.trim()) return setError("Give a reason; it goes in the audit trail.");
    setBusy(true);
    setError(null);
    try {
      unwrap(await api.POST("/admin/role-removals", { body: { user_id: member.id, role, reason: reason.trim() } }));
      onDone(true);
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <section className="op-card op-card-pad" aria-labelledby="rm-h">
      <h2 id="rm-h" className="op-h2">
        Remove {ROLE_LABEL[role]} from {member.username}
      </h2>
      <p className="op-mu" style={{ marginTop: 0 }}>
        They are signed out everywhere, so the role is gone from their next request.
      </p>
      <form className="ad-actform" onSubmit={(e) => void submit(e)}>
        <label className="op-field">
          Reason
          <input className="op-input" value={reason} maxLength={200} onChange={(e) => setReason(e.target.value)} />
        </label>
        {error ? (
          <p className="op-err" role="alert">
            {error}
          </p>
        ) : null}
        <div className="op-row" style={{ gap: 8 }}>
          <button type="submit" className="op-btn" data-variant="ink" disabled={busy}>
            Remove role
          </button>
          <button type="button" className="op-btn" onClick={() => onDone(false)}>
            Cancel
          </button>
        </div>
      </form>
    </section>
  );
}
