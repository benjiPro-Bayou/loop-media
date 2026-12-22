import { idempotencyKey, unwrap, type Schemas, type Video } from "@loop/api-client";
import { Icon } from "@loop/ui";
import { age, navigate, OpsAvatar, OpsLink, OpsNotice } from "@loop/ui/ops";
import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react";
import { useApi } from "./api";
import { clock, minutes, policy, shortId, STATUS_LABEL, TARGET_LABEL, when, type ModReport } from "./format";
import { Player } from "./Player";
import { AdminShell } from "./Shell";

// Admin 03 Case review: the reported video (or account), its creator, the
// breakdown of every report on the same target, the case history, and the
// decision panel. "Take action" on a video removes it (core-api); every
// decision is audited and the reporter is notified. Prev/Next walk the open
// queue. ML signals, strikes and "apply to matching videos" need services
// that are not in scope yet, so they are not shown.
type Profile = Schemas["UserProfile"];
type ReviewComment = Schemas["ReviewComment"];

export function CasePage({ id }: { id: string }) {
  const api = useApi();
  const [report, setReport] = useState<ModReport | null>(null);
  const [related, setRelated] = useState<ModReport[]>([]);
  const [queue, setQueue] = useState<ModReport[]>([]);
  const [video, setVideo] = useState<Video | null | "gone">(null);
  const [comment, setComment] = useState<ReviewComment | null | "gone">(null);
  const [person, setPerson] = useState<Profile | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    setError(null);
    setVideo(null);
    setComment(null);
    setPerson(null);
    try {
      const r = unwrap(
        await api.GET("/moderation/reports/{report_id}", {
          params: { path: { report_id: id } },
        }),
      );
      setReport(r);
      const [rel, q] = await Promise.all([
        api.GET("/moderation/targets/{target_id}/reports", {
          params: { path: { target_id: r.target_id }, query: { limit: 100 } },
        }),
        api.GET("/moderation/reports", {
          params: { query: { status: "open", limit: 100 } },
        }),
      ]);
      setRelated(unwrap(rel).items);
      setQueue(unwrap(q).items);
      let owner: string | null = r.target_type === "user" ? r.target_id : null;
      if (r.target_type === "video") {
        const v = await api.GET("/videos/{video_id}", {
          params: { path: { video_id: r.target_id } },
        });
        if (v.data) {
          setVideo(v.data);
          owner = v.data.creator_id;
        } else setVideo("gone");
      }
      if (r.target_type === "comment") {
        const c = await api.GET("/moderation/comments/{comment_id}", {
          params: { path: { comment_id: r.target_id } },
        });
        if (c.data) {
          setComment(c.data);
          owner = c.data.author_id;
        } else setComment("gone");
      }
      if (owner) {
        const p = await api.GET("/users/{user_id}", {
          params: { path: { user_id: owner } },
        });
        if (p.data) setPerson(p.data);
      }
    } catch (e) {
      setError((e as Error).message);
    }
  }, [api, id]);
  useEffect(() => {
    void load();
  }, [load]);

  const pos = queue.findIndex((q) => q.id === id);
  const prev = pos > 0 ? queue[pos - 1] : undefined;
  const next = pos >= 0 ? queue[pos + 1] : queue.find((q) => q.id !== id);
  const breakdown = useMemo(() => {
    const m = new Map<string, number>();
    for (const r of related) m.set(r.reason, (m.get(r.reason) ?? 0) + 1);
    return [...m.entries()].sort((a, b) => b[1] - a[1]);
  }, [related]);
  const reporters = new Set(related.map((r) => r.reporter_id)).size;

  return (
    <AdminShell
      crumb={`Abuse reports / ${shortId("R", id)}`}
      title={
        <span className="op-row">
          Case review
          {report ? (
            <span className="op-pill" data-tone={report.status === "open" ? "warn" : "ok"}>
              {STATUS_LABEL[report.status]}
            </span>
          ) : null}
          {report?.status === "open" ? <span className="op-pill">Open {age(report.created_at)}</span> : null}
        </span>
      }
      actions={
        <>
          <button type="button" className="op-btn" disabled={!prev} onClick={() => prev && navigate(`/reports/${prev.id}`)}>
            <Icon name="chevron_left" size={16} />
            Prev
          </button>
          <button type="button" className="op-btn" disabled={!next} onClick={() => next && navigate(`/reports/${next.id}`)}>
            Next
            <Icon name="chevron_right" size={16} />
          </button>
        </>
      }
    >
      {error ? <OpsNotice>Could not load this report: {error}</OpsNotice> : null}
      {report ? (
        <div className="op-grid ad-case" data-media={report.target_type === "video" ? undefined : "none"}>
          {report.target_type === "video" ? (
            <div className="op-grid">
              {report.target_type === "video" ? (
                video && video !== "gone" && video.playback ? (
                  <Player playback={video.playback} startMs={report.at_ms} label="Reported video" />
                ) : (
                  <div className="ad-player ad-player-empty">
                    {video === "gone"
                      ? "The video is no longer available (removed or deleted)."
                      : video
                        ? `Video is ${video.state.replace("_", " ")}.`
                        : "Loading video…"}
                  </div>
                )
              ) : null}
              {report.at_ms != null ? <p className="op-mu op-mono">Reported at {clock(report.at_ms)}</p> : null}
            </div>
          ) : null}
          <div className="op-grid">
            <section className="op-card op-card-pad" aria-label="Reported content">
              <div className="op-row">
                <OpsAvatar name={person?.display_name ?? "?"} />
                <div className="op-grow">
                  <strong>{person ? `@${person.handle}` : TARGET_LABEL[report.target_type]}</strong>
                  {person ? (
                    <div className="op-mu" style={{ fontSize: 12.5 }}>
                      {person.display_name} · joined {when(person.created_at)} · {person.followers_count.toLocaleString()} followers
                    </div>
                  ) : null}
                </div>
              </div>
              {comment === "gone" ? <p className="op-mu" style={{ margin: 0 }}>The comment is no longer available.</p> : null}
              {comment && comment !== "gone" ? <CommentText comment={comment} /> : null}
              {video && video !== "gone" && video.caption ? <p style={{ margin: 0 }}>“{video.caption}”</p> : null}
              <div className="op-row op-mono op-mu" style={{ flexWrap: "wrap" }}>
                <span>{shortId(report.target_type[0]!.toUpperCase(), report.target_id)}</span>
                {video && video !== "gone" && video.published_at ? <span>published {when(video.published_at)}</span> : null}
              </div>
            </section>
            <section className="op-card op-card-pad" aria-labelledby="bd-h">
              <div className="op-row">
                <h2 id="bd-h" className="op-h2">
                  Report breakdown
                </h2>
                <div className="op-grow" />
                <span className="op-mono op-mu">
                  {related.length} reports · {reporters} unique
                </span>
              </div>
              <ul className="ad-bars">
                {breakdown.map(([reason, n]) => (
                  <li key={reason}>
                    <div className="op-row">
                      <span className="op-grow">{reason}</span>
                      <span className="op-num">{n}</span>
                    </div>
                    <div className="ad-bar" aria-hidden>
                      <i
                        style={{
                          width: `${(100 * n) / Math.max(1, related.length)}%`,
                        }}
                      />
                    </div>
                  </li>
                ))}
              </ul>
            </section>
            <section className="op-card op-card-pad" aria-labelledby="hist-h">
              <h2 id="hist-h" className="op-h2">
                Case history
              </h2>
              <ol className="ad-history">
                {related.map((r) => (
                  <li key={r.id}>
                    <span className="op-grow">
                      {r.id === id ? <strong>This report</strong> : <OpsLink to={`/reports/${r.id}`}>{shortId("R", r.id)}</OpsLink>}: {policy(r)}
                      {r.details ? <span className="op-mu"> — “{r.details}”</span> : null}
                      {r.status !== "open" ? (
                        <span className="op-mu">
                          {" "}
                          · {STATUS_LABEL[r.status]}
                          {r.decision_note ? `: ${r.decision_note}` : ""}
                        </span>
                      ) : null}
                    </span>
                    <time className="op-mono op-mu" dateTime={r.created_at}>
                      {when(r.created_at)}
                    </time>
                  </li>
                ))}
              </ol>
            </section>
          </div>
          <Decision report={report} onDone={(d) => (next ? navigate(`/reports/${next.id}`) : (setReport(d), void load()))} />
        </div>
      ) : null}
    </AdminShell>
  );
}

/** What a reported comment says, and what it said before each edit (ADR 0059). */
function CommentText({ comment }: { comment: ReviewComment }) {
  return (
    <>
      <blockquote className="ad-quote">{comment.body}</blockquote>
      <p className="op-mu" style={{ margin: 0 }}>
        Written {when(comment.created_at)}
        {comment.deleted_at ? ` · deleted ${when(comment.deleted_at)}` : ""}
      </p>
      {comment.earlier.length ? (
        <details>
          <summary>
            Edited {comment.earlier.length} {comment.earlier.length === 1 ? "time" : "times"}
          </summary>
          <ol className="ad-history">
            {comment.earlier.map((v) => (
              <li key={v.replaced_at}>
                <span className="op-grow">“{v.body}”</span>
                <time className="op-mono op-mu" dateTime={v.replaced_at}>
                  until {when(v.replaced_at)}
                </time>
              </li>
            ))}
          </ol>
        </details>
      ) : null}
    </>
  );
}

function Decision({ report, onDone }: { report: ModReport; onDone: (r: ModReport) => void }) {
  const api = useApi();
  const [status, setStatus] = useState<"action_taken" | "no_violation">("action_taken");
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    setNote("");
    setError(null);
  }, [report.id]);

  if (report.status !== "open") {
    return (
      <section className="op-card op-card-pad" aria-labelledby="dec-h">
        <h2 id="dec-h" className="op-h2">
          Decision
        </h2>
        <p style={{ margin: 0 }}>
          <strong>{STATUS_LABEL[report.status]}</strong>
          {report.decided_at ? (
            <span className="op-mu">
              {" "}
              · {when(report.decided_at)} · took {minutes(Math.round((new Date(report.decided_at).getTime() - new Date(report.created_at).getTime()) / 60000))}
            </span>
          ) : null}
        </p>
        {report.decision_note ? (
          <p className="op-mu" style={{ margin: 0 }}>
            {report.decision_note}
          </p>
        ) : null}
      </section>
    );
  }
  const action = report.target_type === "video" ? "Remove video" : report.target_type === "comment" ? "Remove comment" : "Take action";
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const r = unwrap(
        await api.POST("/moderation/reports/{report_id}/decision", {
          params: {
            path: { report_id: report.id },
            header: { "Idempotency-Key": idempotencyKey() },
          },
          body: { status, ...(note.trim() ? { note: note.trim() } : {}) },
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
    <form className="op-card op-card-pad ad-decision" aria-labelledby="dec-h" onSubmit={(e) => void submit(e)}>
      <h2 id="dec-h" className="op-h2">
        Decision
      </h2>
      <fieldset className="ad-choices">
        <legend className="op-field">Outcome</legend>
        <label>
          <input type="radio" name="status" checked={status === "action_taken"} onChange={() => setStatus("action_taken")} />
          <span>
            <strong>{action}</strong>
            <small>
              Violates {report.reason}. {report.target_type === "video"
                ? "The video is removed for everyone but its creator."
                : report.target_type === "comment"
                  ? "The comment and its replies are removed."
                  : "Recorded on the case."}
            </small>
          </span>
        </label>
        <label>
          <input type="radio" name="status" checked={status === "no_violation"} onChange={() => setStatus("no_violation")} />
          <span>
            <strong>No violation</strong>
            <small>Close the report and leave the content up.</small>
          </span>
        </label>
      </fieldset>
      <label className="op-field">
        Note
        <small>Shown to the reporter with the outcome. Up to 500 characters.</small>
        <textarea className="op-input ad-note" value={note} maxLength={500} onChange={(e) => setNote(e.target.value)} />
      </label>
      {error ? (
        <p className="op-err" role="alert">
          {error}
        </p>
      ) : null}
      <div className="op-grow" />
      <button type="submit" className="op-btn ad-submit" data-variant={status === "action_taken" ? "danger" : "ink"} disabled={busy}>
        {busy ? "Saving…" : status === "action_taken" ? action : "Close as no violation"}
      </button>
    </form>
  );
}
