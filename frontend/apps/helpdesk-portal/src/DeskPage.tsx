import { idempotencyKey, ProblemError, unwrap, type Schemas } from "@loop/api-client";
import { useAuth } from "@loop/auth";
import { Icon, onTabListKeyDown } from "@loop/ui";
import { age, navigate, OpsAvatar, OpsLink, OpsNotice, OpsShell } from "@loop/ui/ops";
import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { useApi } from "./api";
import { CustomerCoins } from "./CustomerCoins";
import { CATEGORY_LABEL, day, PRIORITIES, slaLabel, STATUS_LABEL, ticketRef, time, VIEWS, type Ticket, type TicketDetail, type View } from "./format";

// Design O1 Support desk: queue tabs on the left, the conversation with
// internal notes, macros and reply in the middle, the customer on the
// right. core-api checks the support role and step-up MFA on every call.
// The customer panel shows the profile, the customer's coins (opened on
// purpose, as each look is audited) and previous tickets.
type Profile = Schemas["UserProfile"];
type Macro = Schemas["HelpdeskMacro"];
type Stats = Schemas["HelpdeskStats"];

function message(e: unknown) {
  return e instanceof ProblemError ? (e.problem.detail ?? e.problem.title) : (e as Error).message;
}

export function DeskPage({ ticketId }: { ticketId: string | null }) {
  const api = useApi();
  const { user, signOut } = useAuth();
  const me = user?.profile.sub;
  const [view, setView] = useState<View>("mine");
  const [stats, setStats] = useState<Stats | null>(null);
  const [queue, setQueue] = useState<Ticket[] | null>(null);
  const [next, setNext] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const loadQueue = useCallback(async () => {
    try {
      const [q, s] = await Promise.all([api.GET("/helpdesk/tickets", { params: { query: { view, limit: 50 } } }), api.GET("/helpdesk/stats", {})]);
      const page = unwrap(q);
      setQueue(page.items);
      setNext(page.next_cursor);
      setStats(unwrap(s));
      setError(null);
    } catch (e) {
      setError(message(e));
    }
  }, [api, view]);
  useEffect(() => {
    setQueue(null);
    void loadQueue();
  }, [loadQueue]);

  async function more() {
    if (!next) return;
    try {
      const page = unwrap(await api.GET("/helpdesk/tickets", { params: { query: { view, limit: 50, cursor: next } } }));
      setQueue((cur) => [...(cur ?? []), ...page.items]);
      setNext(page.next_cursor);
    } catch (e) {
      setError(message(e));
    }
  }

  const count = (v: View) => (stats && v !== "solved" ? stats[v] : null);
  const name = (user?.profile.preferred_username as string | undefined) ?? "agent";
  return (
    <OpsShell
      product="SUPPORT"
      productLabel="Help desk · Support"
      nav={[{ section: "Customer operations", items: [{ href: "/", icon: "support_agent", label: "Support desk", current: true }] }]}
      crumb="Customer operations"
      title="Support desk"
      actions={
        stats ? (
          <span className="op-pill" data-tone={stats.breaching_sla ? "warn" : "ok"}>
            {stats.mine} in my queue{stats.breaching_sla ? ` · ${stats.breaching_sla} overdue` : ""}
          </span>
        ) : null
      }
      user={name}
      onSignOut={() => void signOut()}
    >
      {error ? <OpsNotice>Could not load the queue: {error}</OpsNotice> : null}
      <div className="hd-desk" data-open={ticketId ? "ticket" : undefined}>
        <section className="op-card hd-queue" aria-label="Ticket queue">
          <div className="hd-tabs" role="tablist" onKeyDown={onTabListKeyDown} aria-label="Queue">
            {VIEWS.map((v) => (
              <button key={v.id} type="button" role="tab" aria-selected={view === v.id} tabIndex={view === v.id ? 0 : -1} className="hd-tab" onClick={() => setView(v.id)}>
                {v.label}
                {count(v.id) != null ? <span className="hd-count">{count(v.id)!.toLocaleString()}</span> : null}
              </button>
            ))}
          </div>
          <div role="tabpanel" aria-label={VIEWS.find((v) => v.id === view)!.label}>
            <ul className="hd-list">
              {queue === null ? <li className="op-empty">Loading…</li> : null}
              {queue?.length === 0 ? <li className="op-empty">Nothing here.</li> : null}
              {queue?.map((t) => {
                const sla = slaLabel(t);
                return (
                  <li key={t.id}>
                    <OpsLink to={`/tickets/${t.id}`} className="hd-item" aria-current={t.id === ticketId ? "true" : undefined}>
                      <span className="hd-item-top op-mono">
                        <span>
                          {ticketRef(t.number)} · {t.channel}
                        </span>
                        {sla.text ? <span data-late={sla.late || undefined}>{sla.text}</span> : null}
                      </span>
                      <strong className="hd-subject">{t.subject}</strong>
                      <span className="op-row hd-tags">
                        <span className="op-pill" data-tone={t.priority === "urgent" || t.priority === "high" ? "warn" : undefined}>
                          {t.priority}
                        </span>
                        <span className="op-pill">{CATEGORY_LABEL[t.category]}</span>
                        <span className="op-grow" />
                        <span className="op-mu">{age(t.created_at)}</span>
                      </span>
                    </OpsLink>
                  </li>
                );
              })}
              {next ? (
                <li>
                  <button type="button" className="op-btn hd-more" onClick={() => void more()}>
                    Load more
                  </button>
                </li>
              ) : null}
            </ul>
          </div>
        </section>
        {ticketId ? (
          <TicketPane key={ticketId} id={ticketId} me={me} onChange={loadQueue} />
        ) : (
          <section className="op-card hd-blank" aria-label="Ticket">
            <Icon name="support_agent" size={32} />
            <p className="op-mu">Pick a ticket from the queue.</p>
          </section>
        )}
      </div>
    </OpsShell>
  );
}

function TicketPane({ id, me, onChange }: { id: string; me: string | undefined; onChange: () => Promise<void> }) {
  const api = useApi();
  const [t, setT] = useState<TicketDetail | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [customer, setCustomer] = useState<Profile | null>(null);
  const [agents, setAgents] = useState<Record<string, string>>({});
  const [history, setHistory] = useState<Schemas["HelpdeskTicket"][]>([]);
  const [macros, setMacros] = useState<Macro[]>([]);
  const [draft, setDraft] = useState("");
  const [internal, setInternal] = useState(false);
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const box = useRef<HTMLTextAreaElement>(null);

  const show = useCallback(
    async (d: TicketDetail) => {
      setT(d);
      // Names for the agents in the conversation.
      const ids = [...new Set(d.messages.filter((m) => m.from_agent).map((m) => m.author_id))];
      const names: Record<string, string> = {};
      await Promise.all(
        ids.map(async (a) => {
          const p = await api.GET("/users/{user_id}", { params: { path: { user_id: a } } });
          if (p.data) names[a] = p.data.display_name || p.data.handle;
        }),
      );
      setAgents((cur) => ({ ...cur, ...names }));
    },
    [api],
  );

  useEffect(() => {
    let live = true;
    (async () => {
      try {
        const d = unwrap(await api.GET("/helpdesk/tickets/{ticket_id}", { params: { path: { ticket_id: id } } }));
        if (!live) return;
        await show(d);
        const [p, h, m] = await Promise.all([
          api.GET("/users/{user_id}", { params: { path: { user_id: d.requester_id } } }),
          api.GET("/helpdesk/requesters/{user_id}/tickets", { params: { path: { user_id: d.requester_id }, query: { limit: 20 } } }),
          api.GET("/helpdesk/macros", {}),
        ]);
        if (!live) return;
        if (p.data) setCustomer(p.data);
        setHistory(unwrap(h).items.filter((x) => x.id !== id));
        setMacros(unwrap(m).items);
      } catch (e) {
        if (live) setError(message(e));
      }
    })();
    return () => {
      live = false;
    };
  }, [api, id, show]);

  async function change(body: Schemas["HelpdeskTicketChange"], done: string) {
    setBusy(true);
    setNotice(null);
    try {
      await show(unwrap(await api.PATCH("/helpdesk/tickets/{ticket_id}", { params: { path: { ticket_id: id } }, body })));
      setNotice(done);
      await onChange();
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
  }

  async function send(status: "pending" | "solved" | undefined, e?: FormEvent) {
    e?.preventDefault();
    const body = draft.trim();
    if (!body || busy) return;
    setBusy(true);
    setNotice(null);
    try {
      await show(
        unwrap(
          await api.POST("/helpdesk/tickets/{ticket_id}/replies", {
            params: { path: { ticket_id: id }, header: { "Idempotency-Key": idempotencyKey() } },
            body: { body, internal, status: status ?? "pending" },
          }),
        ),
      );
      setDraft("");
      setNotice(internal ? "Note added." : status === "solved" ? "Sent and solved." : "Sent. Waiting on the customer.");
      setInternal(false);
      await onChange();
    } catch (err) {
      setError(message(err));
    } finally {
      setBusy(false);
    }
  }

  if (error && !t) return <OpsNotice>Could not load this ticket: {error}</OpsNotice>;
  if (!t)
    return (
      <section className="op-card hd-blank" aria-label="Ticket">
        <p className="op-mu">Loading…</p>
      </section>
    );

  const handle = customer ? customer.handle : "customer";
  const mine = t.assignee_id === me;
  return (
    <>
      <section className="op-card hd-convo" aria-label={`Ticket ${ticketRef(t.number)}`}>
        <header className="hd-convo-head">
          <button type="button" className="op-btn hd-back" onClick={() => navigate("/")} aria-label="Back to queue">
            <Icon name="arrow_back" size={16} />
          </button>
          <div className="op-grow">
            <h2 className="hd-h2">{t.subject}</h2>
            <div className="op-mono op-mu hd-meta">
              {ticketRef(t.number)} · via {t.channel} · {handle} · created {age(t.created_at)} ago ·{" "}
              <span className="op-pill" data-tone={t.status === "solved" ? "ok" : undefined}>
                {STATUS_LABEL[t.status]}
              </span>
            </div>
          </div>
          <div className="op-row hd-actions">
            <label className="hd-select">
              <span>Priority</span>
              <select
                className="op-input"
                value={t.priority}
                disabled={busy}
                onChange={(e) => void change({ priority: e.target.value as Schemas["TicketPriority"] }, "Priority changed.")}
              >
                {PRIORITIES.map((p) => (
                  <option key={p} value={p}>
                    {p}
                  </option>
                ))}
              </select>
            </label>
            <button
              type="button"
              className="op-btn"
              disabled={busy}
              onClick={() => void change({ assign: mine ? "nobody" : "me" }, mine ? "Released." : "Assigned to you.")}
            >
              {mine ? "Release" : t.assignee_id ? "Take over" : "Assign to me"}
            </button>
            <button
              type="button"
              className="op-btn"
              disabled={busy || t.priority === "urgent"}
              onClick={() => void change({ priority: "urgent" }, "Escalated to urgent.")}
            >
              Escalate
            </button>
          </div>
        </header>
        <ol className="hd-thread" aria-label="Conversation">
          {t.messages.map((m) => {
            const who = m.from_agent ? `${agents[m.author_id] ?? "Agent"} (Loop Support)` : handle;
            if (m.internal)
              return (
                <li key={m.id} className="hd-note">
                  <strong>Internal note</strong> · {agents[m.author_id] ?? "Agent"} · <span className="op-mono">{time(m.created_at)}</span>
                  <p>{m.body}</p>
                </li>
              );
            return (
              <li key={m.id} className="hd-msg" data-agent={m.from_agent || undefined}>
                <OpsAvatar name={m.from_agent ? (agents[m.author_id] ?? "Agent") : handle} />
                <div className="hd-bubble">
                  <div className="op-row">
                    <strong>{who}</strong>
                    <span className="op-grow" />
                    <span className="op-mono hd-time">{time(m.created_at)}</span>
                  </div>
                  <p>{m.body}</p>
                </div>
              </li>
            );
          })}
        </ol>
        <form className="hd-reply" onSubmit={(e) => void send("pending", e)}>
          {macros.length ? (
            <div className="hd-macros" role="group" aria-label="Macros">
              <span className="op-mu">Macros</span>
              {macros.map((m) => (
                <button
                  key={m.id}
                  type="button"
                  className="op-btn"
                  onClick={() => {
                    setDraft((d) => (d.trim() ? `${d.trimEnd()}\n\n${m.body}` : m.body));
                    box.current?.focus();
                  }}
                >
                  {m.title}
                </button>
              ))}
            </div>
          ) : null}
          <label className="hd-sr" htmlFor="hd-reply">
            {internal ? "Note for agents" : `Reply to ${handle}`}
          </label>
          <textarea
            id="hd-reply"
            ref={box}
            className="op-input hd-box"
            data-internal={internal || undefined}
            placeholder={internal ? "Note for other agents (the customer never sees it)…" : `Reply to ${handle}…`}
            value={draft}
            maxLength={5000}
            onChange={(e) => setDraft(e.target.value)}
          />
          <div className="op-row hd-send">
            <label className="hd-check">
              <input type="checkbox" checked={internal} onChange={(e) => setInternal(e.target.checked)} />
              Internal note
            </label>
            <span className="op-grow" />
            {notice ? (
              <span className="op-mu" role="status">
                {notice}
              </span>
            ) : null}
            {internal ? (
              <button type="button" className="op-btn" data-variant="ink" disabled={busy || !draft.trim()} onClick={() => void send(undefined)}>
                Add note
              </button>
            ) : (
              <>
                <button type="submit" className="op-btn" disabled={busy || !draft.trim()}>
                  Send &amp; pending
                </button>
                <button type="button" className="op-btn" data-variant="ink" disabled={busy || !draft.trim()} onClick={() => void send("solved")}>
                  Send &amp; solve
                </button>
              </>
            )}
          </div>
          {error ? <OpsNotice>{error}</OpsNotice> : null}
        </form>
      </section>
      <aside className="op-card op-card-pad hd-customer" aria-label="Customer">
        <div className="op-row">
          <OpsAvatar name={customer?.display_name ?? handle} />
          <div className="op-grow">
            <strong>@{handle}</strong>
            <div className="op-mono op-mu hd-small">
              {customer ? `${customer.display_name} · since ${new Date(customer.created_at).getFullYear()}` : t.requester_id}
            </div>
          </div>
        </div>
        {customer ? (
          <dl className="hd-facts">
            <div>
              <dt>Followers</dt>
              <dd className="op-mono">{customer.followers_count.toLocaleString()}</dd>
            </div>
            <div>
              <dt>Following</dt>
              <dd className="op-mono">{customer.following_count.toLocaleString()}</dd>
            </div>
            <div>
              <dt>Likes</dt>
              <dd className="op-mono">{customer.likes_count.toLocaleString()}</dd>
            </div>
            <div>
              <dt>Joined</dt>
              <dd className="op-mono">{day(customer.created_at)}</dd>
            </div>
          </dl>
        ) : null}
        <CustomerCoins key={t.requester_id} userId={t.requester_id} />
        <h3 className="hd-h3">Previous tickets</h3>
        {history.length ? (
          <ul className="hd-history">
            {history.map((h) => (
              <li key={h.id}>
                <OpsLink to={`/tickets/${h.id}`}>{ticketRef(h.number)}</OpsLink> · {h.subject} ·{" "}
                <span className="op-mu">{STATUS_LABEL[h.status].toLowerCase()}</span>
              </li>
            ))}
          </ul>
        ) : (
          <p className="op-mu hd-small">None.</p>
        )}
      </aside>
    </>
  );
}
