import { idempotencyKey, unwrap, type Schemas } from "@loop/api-client";
import { age, OpsLink, OpsNotice } from "@loop/ui/ops";
import { useCallback, useEffect, useState } from "react";
import { useApi } from "./api";
import { AdminShell } from "./Shell";

// Child safety (ADR 0054): uploads that matched a known child-abuse hash
// list. They were never published and their creators are suspended. The
// media is deliberately not shown here. Trust and safety reports each
// case to a hotline and records its report number, or dismisses a false
// match (reinstating the account is a separate action on the user page).
type SafetyCase = Schemas["SafetyCase"];
type Status = SafetyCase["status"];
const STATUSES: Status[] = ["open", "reported", "dismissed"];

export function SafetyPage() {
  const api = useApi();
  const [status, setStatus] = useState<Status>("open");
  const [items, setItems] = useState<SafetyCase[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const load = useCallback(() => {
    api
      .GET("/moderation/safety-cases", { params: { query: { status, limit: 100 } } })
      .then((r) => (setItems(unwrap(r).items), setError(null)))
      .catch((e: Error) => setError(e.message));
  }, [api, status]);
  useEffect(load, [load]);
  return (
    <AdminShell crumb="Trust & Safety" title="Child safety">
      <p className="op-mu">
        Matches against known child-abuse hash lists. Report every real match to the hotline within 24 hours and record its report number. Never download or share the
        file; the original is kept in restricted storage for the authorities.
      </p>
      <label className="ad-sort">
        <span className="ad-sr">Case status</span>
        <select className="op-input" value={status} onChange={(e) => setStatus(e.target.value as Status)}>
          {STATUSES.map((s) => (
            <option key={s} value={s}>
              Status: {s}
            </option>
          ))}
        </select>
      </label>
      {error ? <OpsNotice>Could not load cases: {error}</OpsNotice> : null}
      {items && items.length === 0 ? <p className="op-mu">No {status} cases.</p> : null}
      <ul className="ad-shop-list">
        {(items ?? []).map((c) => (
          <CaseCard key={c.id} c={c} onDone={load} />
        ))}
      </ul>
    </AdminShell>
  );
}

function CaseCard({ c, onDone }: { c: SafetyCase; onDone: () => void }) {
  const api = useApi();
  const [hotline, setHotline] = useState("NCMEC CyberTipline");
  const [reference, setReference] = useState("");
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const decide = async (status: "reported" | "dismissed") => {
    setBusy(true);
    try {
      unwrap(
        await api.POST("/moderation/safety-cases/{case_id}/decision", {
          params: { path: { case_id: c.id }, header: { "Idempotency-Key": idempotencyKey() } },
          body: status === "reported" ? { status, hotline: hotline.trim(), reference: reference.trim(), note: note.trim() } : { status, note: note.trim() },
        }),
      );
      onDone();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };
  const how = c.kind === "md5" ? "exact file match" : `perceptual match, distance ${c.distance} at ${(c.frame_ms / 1000).toFixed(0)} s`;
  return (
    <li className="op-card ad-shop-card">
      <div className="ad-shop-body">
        <h3 className="op-h2">
          {c.source} · {how}
        </h3>
        <p className="op-mu">
          Video {c.video_id} · <OpsLink to={`/users/${c.creator_id}`}>creator</OpsLink> · {age(c.created_at)}
        </p>
        {c.status !== "open" ? (
          <p>
            {c.status === "reported" ? `Reported to ${c.hotline}, report ${c.reference}.` : "Dismissed as a false match."} {c.note}
          </p>
        ) : (
          <>
            <div className="op-row" style={{ gap: 8, flexWrap: "wrap" }}>
              <label>
                <span className="ad-sr">Hotline</span>
                <input className="op-input" value={hotline} onChange={(e) => setHotline(e.target.value)} maxLength={80} placeholder="Hotline" />
              </label>
              <label>
                <span className="ad-sr">Hotline report number</span>
                <input className="op-input" value={reference} onChange={(e) => setReference(e.target.value)} maxLength={120} placeholder="Report number" />
              </label>
              <label style={{ flex: 1 }}>
                <span className="ad-sr">Note</span>
                <input className="op-input" value={note} onChange={(e) => setNote(e.target.value)} maxLength={500} placeholder="Note" />
              </label>
            </div>
            {error ? <OpsNotice>{error}</OpsNotice> : null}
            <div className="op-row" style={{ gap: 8 }}>
              <button type="button" className="op-btn" data-variant="ink" disabled={busy || !reference.trim() || !hotline.trim()} onClick={() => void decide("reported")}>
                Record hotline report
              </button>
              <button type="button" className="op-btn" disabled={busy || !note.trim()} onClick={() => void decide("dismissed")}>
                Dismiss as false match
              </button>
            </div>
          </>
        )}
      </div>
    </li>
  );
}
