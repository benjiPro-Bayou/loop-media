"use client";
import { unwrap } from "@loop/api-client";
import { Button, ProblemNotice } from "@loop/ui";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Suspense, useState } from "react";
import { AppShell } from "@/components/AppShell";
import { useApi } from "@/lib/api";
import { CLOSING, type Closing } from "@/lib/closure";

// Asks before closing the account (ADR 0066). Deleting needs the username
// typed. Afterwards ApiProvider shows ClosedAccount.
function CloseAccount() {
  const kind: Closing = useSearchParams().get("kind") === "deactivated" ? "deactivated" : "deletion";
  const { api, me, setMe } = useApi();
  const [typed, setTyped] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const text = CLOSING[kind];
  const sure = !!me && (kind === "deactivated" || typed.trim().replace(/^@/, "").toLowerCase() === me.handle);
  async function close() {
    if (!me) return;
    setBusy(true);
    setError(null);
    try {
      setMe({ ...me, closure: unwrap(await api.PUT("/users/me/closure", { body: { kind } })) });
    } catch (e) {
      setError(e instanceof Error ? e.message : "Please try again.");
      setBusy(false);
    }
  }
  return (
    <form
      className="page"
      onSubmit={(e) => {
        e.preventDefault();
        if (sure && !busy) void close();
      }}
    >
      <h1 className="page-h1">{text.title}</h1>
      <ul style={{ margin: 0, paddingLeft: 20, display: "grid", gap: 8 }}>
        {text.points.map((p) => (
          <li key={p}>{p}</li>
        ))}
      </ul>
      {kind === "deletion" && me ? (
        <label style={{ display: "grid", gap: 6, maxWidth: 360 }}>
          <span>
            Type your username, <strong>{me.handle}</strong>, to confirm
          </span>
          <input type="text" autoComplete="off" autoCapitalize="none" spellCheck={false} value={typed} onChange={(e) => setTyped(e.target.value)} />
        </label>
      ) : null}
      {error ? <ProblemNotice title="Your account is still open" detail={error} /> : null}
      <div className="row" style={{ gap: 12 }}>
        <Button type="submit" variant="primary" disabled={!sure || busy}>
          {text.button}
        </Button>
        <Link href="/settings" className="lp-btn">
          Cancel
        </Link>
      </div>
    </form>
  );
}

export default function CloseAccountPage() {
  return (
    <AppShell>
      <Suspense fallback={null}>
        <CloseAccount />
      </Suspense>
    </AppShell>
  );
}
