"use client";
import { searchHelp } from "@loop/api-client";
import { useState } from "react";
import { AppShell } from "@/components/AppShell";

// Help center (ADR 0067): the same questions and answers as in the phone app.
export default function HelpPage() {
  const [text, setText] = useState("");
  const topics = searchHelp(text);
  return (
    <AppShell>
      <div className="page help">
        <h1 className="page-h1">Help center</h1>
        <input type="search" aria-label="Search for help" placeholder="Search for help" value={text} onChange={(e) => setText(e.target.value)} />
        {topics.map((t) => (
          <section key={t.title} aria-label={t.title}>
            <h2 className="comments-h">{t.title}</h2>
            {t.questions.map(({ q, a }) => (
              <details key={q}>
                <summary>{q}</summary>
                <p>{a}</p>
              </details>
            ))}
          </section>
        ))}
        {topics.length ? null : (
          <p className="muted" role="status">
            No answers found. Try other words.
          </p>
        )}
        <p className="muted small">Still stuck? In the Loop app, open Settings and choose Contact support. We reply there.</p>
      </div>
    </AppShell>
  );
}
