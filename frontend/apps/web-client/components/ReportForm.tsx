"use client";
import { idempotencyKey, unwrap, type Schemas } from "@loop/api-client";
import { Button, ProblemNotice } from "@loop/ui";
import { useState } from "react";
import { useApi } from "@/lib/api";
import { REPORT_REASONS } from "@/lib/reports";

/** Pick a reason and send a report about a comment, a video or an account. */
export function ReportForm({ type, id, onSent, onClose }: { type: Schemas["ReportTargetType"]; id: string; onSent: () => void; onClose: () => void }) {
  const { api } = useApi();
  const [reason, setReason] = useState<string>(REPORT_REASONS[0]);
  const [error, setError] = useState<Error | null>(null);
  const [busy, setBusy] = useState(false);
  async function send() {
    setBusy(true);
    setError(null);
    try {
      unwrap(await api.POST("/reports", { params: { header: { "Idempotency-Key": idempotencyKey() } }, body: { target_type: type, target_id: id, reason } }));
      onSent();
    } catch (e) {
      setError(e as Error);
      setBusy(false);
    }
  }
  return (
    <div className="comment-menu">
      <label className="small grow">
        Why are you reporting it?
        <select value={reason} onChange={(e) => setReason(e.target.value)}>
          {REPORT_REASONS.map((r) => (
            <option key={r}>{r}</option>
          ))}
        </select>
      </label>
      <Button variant="primary" disabled={busy} onClick={() => void send()}>
        Send report
      </Button>
      <Button variant="ghost" onClick={onClose}>
        Cancel
      </Button>
      {error ? <ProblemNotice title="Report not sent" detail={error.message} /> : null}
    </div>
  );
}
