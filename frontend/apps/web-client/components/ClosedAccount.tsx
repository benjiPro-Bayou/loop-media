"use client";
import { unwrap, type LoopClient, type Schemas } from "@loop/api-client";
import { useAuth } from "@loop/auth";
import { Button, Icon, Logo, ProblemNotice } from "@loop/ui";
import { useState } from "react";
import { closedText } from "@/lib/closure";

/** All an account its owner closed can open (ADR 0066): bring it back, or
 * sign out. */
export function ClosedAccount({ api, me, closure, onOpen }: { api: LoopClient; me: Schemas["User"]; closure: Schemas["AccountClosure"]; onOpen: (me: Schemas["User"]) => void }) {
  const { signOut } = useAuth();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(false);
  const text = closedText(closure);
  async function reopen() {
    setBusy(true);
    setError(false);
    try {
      unwrap(await api.DELETE("/users/me/closure"));
      const { closure: _, ...open } = me;
      onOpen(open);
    } catch {
      setError(true);
      setBusy(false);
    }
  }
  return (
    <main className="lp-empty feed-empty">
      <Logo />
      <Icon name={closure.kind === "deletion" ? "delete" : "pause_circle"} size={40} />
      <h1 className="page-h1">{text.title}</h1>
      <p className="muted">{text.detail}</p>
      {error ? <ProblemNotice title="That didn’t work" detail="Please try again." /> : null}
      <div className="row" style={{ gap: 12, justifyContent: "center" }}>
        <Button variant="primary" disabled={busy} onClick={() => void reopen()}>
          {text.back}
        </Button>
        <Button onClick={() => void signOut()}>Sign out</Button>
      </div>
    </main>
  );
}
