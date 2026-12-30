import { idempotencyKey, unwrap, type Schemas } from "@loop/api-client";
import { age, OpsAvatar, OpsLink, OpsNotice } from "@loop/ui/ops";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { useApi } from "./api";
import {
  ACTION_LABEL,
  policy,
  POLICY_REASONS,
  shortId,
  STANDING_LABEL,
  STATUS_LABEL,
  standingText,
  VIDEO_STATE_LABEL,
  when,
  type AccountActionKind,
  type ModReport,
} from "./format";
import { AdminShell } from "./Shell";
import { onTabListKeyDown } from "@loop/ui";

// Admin 08 User detail: who the account is, its standing, counts, and the
// enforcement history; Restrict / Suspend / Ban / Strike / Reinstate with a
// reason (audited, step-up MFA). Content and Reports tabs list the account's
// videos and the reports on it. The design's logins and devices, linked
// accounts, payments, PII reveal, message, force reset and revoke sessions
// need identity data core-api does not hold (ADR 0022 OQ-U4).
type Detail = Schemas["AdminUserDetail"];
const TABS = ["Overview", "Content", "Reports"] as const;

export function UserPage({ id }: { id: string }) {
  const api = useApi();
  const [d, setD] = useState<Detail | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [tab, setTab] = useState<(typeof TABS)[number]>("Overview");
  const [acting, setActing] = useState<AccountActionKind | null>(null);
  const [done, setDone] = useState<string | null>(null);

  useEffect(() => {
    api
      .GET("/admin/users/{user_id}", { params: { path: { user_id: id } } })
      .then((r) => setD(unwrap(r)))
      .catch((e: Error) => setError(e.message));
  }, [api, id]);

  const u = d?.user;
  const actions: { kind: AccountActionKind; label: string; variant?: string }[] = d?.standing
    ? [
        { kind: "strike", label: "Strike" },
        { kind: "reinstate", label: "Reinstate", variant: "ink" },
      ]
    : [
        { kind: "strike", label: "Strike" },
        { kind: "restrict", label: "Restrict" },
        { kind: "suspend", label: "Suspend…" },
        { kind: "ban", label: "Ban account", variant: "danger" },
      ];
  if (d?.standing && d.standing.status !== "banned") actions.splice(1, 0, { kind: "ban", label: "Ban account", variant: "danger" });
  return (
    <AdminShell
      crumb={`Users / ${shortId("U", id)}`}
      title={u ? `@${u.handle}` : "User"}
      actions={
        d ? (
          <div className="op-row ad-actions">
            {actions.map((a) => (
              <button
                key={a.kind}
                type="button"
                className="op-btn"
                data-variant={a.variant}
                aria-pressed={acting === a.kind}
                onClick={() => {
                  setDone(null);
                  setActing(acting === a.kind ? null : a.kind);
                }}
              >
                {a.label}
              </button>
            ))}
          </div>
        ) : null
      }
    >
      {error ? <OpsNotice>Could not load this user: {error}</OpsNotice> : null}
      {done ? <OpsNotice tone="ok">{done}</OpsNotice> : null}
      {d && acting ? (
        <ActionForm
          userId={id}
          kind={acting}
          onCancel={() => setActing(null)}
          onDone={(next) => {
            setD(next);
            setDone(`${ACTION_LABEL[acting]} · recorded in the audit trail.`);
            setActing(null);
          }}
        />
      ) : null}
      {d && u ? (
        <>
          <section className="op-card op-card-pad ad-profile" aria-label="Account summary">
            <OpsAvatar name={u.display_name || u.handle} src={u.photo_url} />
            <div className="op-grow">
              <div className="op-row" style={{ flexWrap: "wrap" }}>
                <h2 className="op-h2" style={{ margin: 0 }}>
                  {u.display_name}
                </h2>
                {d.standing ? (
                  <span className="op-pill" data-tone={d.standing.status === "restricted" ? "warn" : "bad"}>
                    {STANDING_LABEL[d.standing.status]}
                    {d.standing.until ? ` · until ${when(d.standing.until)}` : ""}
                  </span>
                ) : (
                  <span className="op-pill" data-tone="ok">
                    Active
                  </span>
                )}
              </div>
              <p className="op-mono op-mu" style={{ margin: "4px 0 0" }}>
                {u.id} · joined {when(u.created_at)}
              </p>
            </div>
            <dl className="ad-stats">
              <div>
                <dt>Followers</dt>
                <dd>{d.followers.toLocaleString()}</dd>
              </div>
              <div>
                <dt>Videos</dt>
                <dd>{d.videos_published.toLocaleString()}</dd>
              </div>
              <div>
                <dt>Reports on account</dt>
                <dd>{d.reports_total.toLocaleString()}</dd>
              </div>
              <div>
                <dt>Strikes (90 days)</dt>
                <dd>{d.strikes}</dd>
              </div>
            </dl>
          </section>
          {u.photo_url ? (
            <RemovePhoto
              userId={id}
              onDone={() => {
                const { photo_url: _, ...user } = u;
                setD({ ...d, user });
                setDone("Profile photo removed · recorded in the audit trail.");
              }}
            />
          ) : null}
          <div className="op-row ad-tabs" role="tablist" onKeyDown={onTabListKeyDown} aria-label="User sections">
            {TABS.map((t) => (
              <button key={t} type="button" role="tab" aria-selected={t === tab} tabIndex={t === tab ? 0 : -1} className="ad-tab" onClick={() => setTab(t)}>
                {t}
                {t === "Content" ? <span className="ad-count">{d.videos_total}</span> : null}
                {t === "Reports" ? <span className="ad-count">{d.reports_total}</span> : null}
              </button>
            ))}
          </div>
          {tab === "Overview" ? <Overview d={d} /> : tab === "Content" ? <Content userId={id} /> : <Reports userId={id} />}
        </>
      ) : null}
    </AdminShell>
  );
}

/** Takes down a photo that breaks the rules (ADR 0064). */
function RemovePhoto({ userId, onDone }: { userId: string; onDone: () => void }) {
  const api = useApi();
  const [open, setOpen] = useState(false);
  const [reason, setReason] = useState<string>(POLICY_REASONS[0]);
  const [error, setError] = useState<string | null>(null);
  if (!open) {
    return (
      <button type="button" className="op-btn" onClick={() => setOpen(true)}>
        Remove profile photo
      </button>
    );
  }
  const remove = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    try {
      unwrap(await api.POST("/admin/users/{user_id}/photo-removal", { params: { path: { user_id: userId } }, body: { reason } }));
      onDone();
    } catch (err) {
      setError((err as Error).message);
    }
  };
  return (
    <form className="op-card op-card-pad op-row" aria-label="Remove profile photo" onSubmit={(e) => void remove(e)}>
      <label>
        Reason{" "}
        <select className="op-input" value={reason} onChange={(e) => setReason(e.target.value)}>
          {POLICY_REASONS.map((r) => (
            <option key={r}>{r}</option>
          ))}
        </select>
      </label>
      <button type="submit" className="op-btn" data-variant="danger">
        Remove photo
      </button>
      <button type="button" className="op-btn" onClick={() => setOpen(false)}>
        Cancel
      </button>
      {error ? <OpsNotice>{error}</OpsNotice> : null}
    </form>
  );
}

function Overview({ d }: { d: Detail }) {
  const rows: [string, string][] = [
    ["User ID", d.user.id],
    ["Handle", `@${d.user.handle}`],
    ["Display name", d.user.display_name],
    ["Joined", when(d.user.created_at)],
    ["Standing", standingText(d.standing)],
    ["Following", d.following.toLocaleString()],
    ["Videos (all states)", d.videos_total.toLocaleString()],
    ["Open reports on account", d.reports_open.toLocaleString()],
  ];
  return (
    <div className="op-grid op-split">
      <section className="op-card op-card-pad" aria-labelledby="acct-h">
        <h2 id="acct-h" className="op-h2">
          Account
        </h2>
        <dl className="ad-kv">
          {rows.map(([k, v]) => (
            <div key={k}>
              <dt>{k}</dt>
              <dd className={k === "User ID" ? "op-mono" : undefined}>{v}</dd>
            </div>
          ))}
        </dl>
      </section>
      <section className="op-card op-card-pad" aria-labelledby="enf-h">
        <h2 id="enf-h" className="op-h2">
          Enforcement history
        </h2>
        {d.actions.length === 0 ? <p className="op-mu">No actions on this account.</p> : null}
        <ol className="ad-history">
          {d.actions.map((a) => (
            <li key={a.id}>
              <span className="op-mono op-mu">{when(a.created_at)}</span>
              <span>
                <strong>{ACTION_LABEL[a.action]}</strong> · {a.reason}
                {a.until ? <span className="op-mu"> · until {when(a.until)}</span> : null}
                {a.note ? <div className="op-mu">{a.note}</div> : null}
              </span>
            </li>
          ))}
        </ol>
      </section>
    </div>
  );
}

const ACTION_COPY: Record<AccountActionKind, { title: string; detail: string; days: boolean; submit: string }> = {
  restrict: { title: "Restrict account", detail: "Turns off uploads, comments, messages and LIVE. Watching still works.", days: true, submit: "Restrict" },
  suspend: { title: "Suspend account", detail: "Refuses everything except reading the account and contacting support.", days: true, submit: "Suspend" },
  ban: { title: "Ban account", detail: "A suspension with no end. The person can still contact support.", days: false, submit: "Ban account" },
  reinstate: { title: "Reinstate account", detail: "Lifts the restriction, suspension or ban now.", days: false, submit: "Reinstate" },
  strike: { title: "Give a strike", detail: "Recorded on the account; strikes count for 90 days.", days: false, submit: "Give strike" },
};

function ActionForm({ userId, kind, onCancel, onDone }: { userId: string; kind: AccountActionKind; onCancel: () => void; onDone: (d: Detail) => void }) {
  const api = useApi();
  const copy = ACTION_COPY[kind];
  const [reason, setReason] = useState<string>(kind === "reinstate" ? "" : POLICY_REASONS[0]);
  const [days, setDays] = useState(kind === "restrict" ? 7 : kind === "suspend" ? 3 : 0);
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const r = unwrap(
        await api.POST("/admin/users/{user_id}/actions", {
          params: { path: { user_id: userId }, header: { "Idempotency-Key": idempotencyKey() } },
          body: { action: kind, reason: reason.trim(), ...(note.trim() ? { note: note.trim() } : {}), ...(copy.days ? { days } : {}) },
        }),
      );
      onDone(r);
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <form className="op-card op-card-pad ad-actform" aria-labelledby="act-h" onSubmit={(e) => void submit(e)}>
      <h2 id="act-h" className="op-h2">
        {copy.title}
      </h2>
      <p className="op-mu" style={{ margin: 0 }}>
        {copy.detail}
      </p>
      <div className="op-row ad-filters">
        <label className="op-field">
          Reason
          {kind === "reinstate" ? (
            <input className="op-input" required maxLength={80} value={reason} placeholder="For example: Appeal upheld" onChange={(e) => setReason(e.target.value)} />
          ) : (
            <select className="op-input" value={reason} onChange={(e) => setReason(e.target.value)}>
              {POLICY_REASONS.map((r) => (
                <option key={r}>{r}</option>
              ))}
            </select>
          )}
        </label>
        {copy.days ? (
          <label className="op-field">
            Length
            <select className="op-input" value={days} onChange={(e) => setDays(Number(e.target.value))}>
              {[1, 3, 7, 30, 90].map((n) => (
                <option key={n} value={n}>
                  {n} {n === 1 ? "day" : "days"}
                </option>
              ))}
              <option value={0}>Until reinstated</option>
            </select>
          </label>
        ) : null}
      </div>
      <label className="op-field">
        Note
        <small>Visible to auditors. Up to 500 characters.</small>
        <textarea className="op-input ad-note" value={note} maxLength={500} onChange={(e) => setNote(e.target.value)} />
      </label>
      {error ? (
        <p className="op-err" role="alert">
          {error}
        </p>
      ) : null}
      <div className="op-row">
        <button type="submit" className="op-btn" data-variant={kind === "ban" || kind === "suspend" ? "danger" : "ink"} disabled={busy || !reason.trim()}>
          {busy ? "Saving…" : copy.submit}
        </button>
        <button type="button" className="op-btn" onClick={onCancel}>
          Cancel
        </button>
      </div>
    </form>
  );
}

function usePaged<T>(fetch: (cursor?: string) => Promise<{ items: T[]; next_cursor: string | null }>) {
  const [items, setItems] = useState<T[]>([]);
  const [cursor, setCursor] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const load = useCallback(
    async (from?: string) => {
      setLoading(true);
      setError(null);
      try {
        const page = await fetch(from);
        setItems((prev) => (from ? [...prev, ...page.items] : page.items));
        setCursor(page.next_cursor);
      } catch (e) {
        setError((e as Error).message);
      } finally {
        setLoading(false);
      }
    },
    [fetch],
  );
  useEffect(() => {
    void load();
  }, [load]);
  return { items, cursor, loading, error, more: () => cursor && void load(cursor) };
}

function Content({ userId }: { userId: string }) {
  const api = useApi();
  const fetch = useCallback(
    async (cursor?: string) =>
      unwrap(await api.GET("/admin/videos", { params: { query: { creator_id: userId, limit: 20, ...(cursor ? { cursor } : {}) } } })),
    [api, userId],
  );
  const { items, cursor, loading, error, more } = usePaged(fetch);
  return (
    <section className="op-card" aria-label="Videos">
      {error ? <OpsNotice>Could not load videos: {error}</OpsNotice> : null}
      <div className="ad-scroll" tabIndex={0} role="group" aria-label="Table, scrolls sideways on small screens">
        <table className="op-table">
          <thead>
            <tr>
              <th scope="col">Video</th>
              <th scope="col">Views</th>
              <th scope="col">Reports</th>
              <th scope="col">Status</th>
            </tr>
          </thead>
          <tbody>
            {items.map((v) => (
              <tr key={v.video.id} className="ad-rowlink">
                <td>
                  <OpsLink to={`/content?q=${v.video.id}`}>{v.video.caption || "Untitled video"}</OpsLink>
                  <div className="op-mono op-mu">
                    {shortId("V", v.video.id)} · {age(v.video.created_at)}
                  </div>
                </td>
                <td className="op-num">{v.views.toLocaleString()}</td>
                <td className="op-num">{v.reports.toLocaleString()}</td>
                <td>
                  <span className="op-pill" data-tone={v.video.state === "published" ? "ok" : v.video.state === "removed" || v.video.state === "rejected" ? "bad" : "warn"}>
                    {VIDEO_STATE_LABEL[v.video.state]}
                  </span>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {!loading && items.length === 0 && !error ? <p className="op-empty">No videos.</p> : null}
      {cursor && !loading ? (
        <div className="op-row" style={{ padding: 12, justifyContent: "center" }}>
          <button type="button" className="op-btn" onClick={more}>
            Load more
          </button>
        </div>
      ) : null}
    </section>
  );
}

function Reports({ userId }: { userId: string }) {
  const api = useApi();
  const fetch = useCallback(
    async (cursor?: string) =>
      unwrap(await api.GET("/moderation/targets/{target_id}/reports", { params: { path: { target_id: userId }, query: { limit: 20, ...(cursor ? { cursor } : {}) } } })),
    [api, userId],
  );
  const { items, cursor, loading, error, more } = usePaged<ModReport>(fetch);
  return (
    <section className="op-card" aria-label="Reports on this account">
      {error ? <OpsNotice>Could not load reports: {error}</OpsNotice> : null}
      <div className="ad-scroll" tabIndex={0} role="group" aria-label="Table, scrolls sideways on small screens">
        <table className="op-table">
          <thead>
            <tr>
              <th scope="col">ID</th>
              <th scope="col">Policy</th>
              <th scope="col">Age</th>
              <th scope="col">Status</th>
            </tr>
          </thead>
          <tbody>
            {items.map((r) => (
              <tr key={r.id} className="ad-rowlink">
                <td className="op-mono">
                  <OpsLink to={`/reports/${r.id}`}>{shortId("R", r.id)}</OpsLink>
                </td>
                <td>{policy(r)}</td>
                <td className="op-mono">{age(r.created_at)}</td>
                <td>
                  <span className="op-pill" data-tone={r.status === "open" ? "warn" : "ok"}>
                    {STATUS_LABEL[r.status]}
                  </span>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {!loading && items.length === 0 && !error ? <p className="op-empty">No reports on this account. Reports on its videos are under Content.</p> : null}
      {cursor && !loading ? (
        <div className="op-row" style={{ padding: 12, justifyContent: "center" }}>
          <button type="button" className="op-btn" onClick={more}>
            Load more
          </button>
        </div>
      ) : null}
    </section>
  );
}
