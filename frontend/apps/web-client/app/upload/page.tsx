"use client";
import { idempotencyKey, unwrap, type Schemas } from "@loop/api-client";
import { Button, Icon, ProblemNotice } from "@loop/ui";
import Link from "next/link";
import { useRef, useState } from "react";
import { AppShell } from "@/components/AppShell";
import { renderCaption } from "@/components/VideoCard";
import { useApi } from "@/lib/api";

// W5 Upload studio: file status, description, phone preview, Post. The
// file goes straight to object storage on a presigned URL; the API never
// sees the bytes. Cover, location, audience, schedule and the permission
// toggles wait for their APIs.
type ContentType = Schemas["StartUploadRequest"]["content_type"];
const ACCEPTED: ContentType[] = ["video/mp4", "video/quicktime", "video/webm"];
const MAX_CAPTION = 2200;

type Phase = { kind: "idle" } | { kind: "uploading"; pct: number } | { kind: "done"; videoId: string } | { kind: "error"; error: Error };

function putWithProgress(url: string, file: File, headers: Record<string, string>, onPct: (n: number) => void): Promise<void> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("PUT", url);
    // Content-Length is set by the browser from the body.
    for (const [k, v] of Object.entries(headers)) if (k.toLowerCase() !== "content-length") xhr.setRequestHeader(k, v);
    xhr.upload.onprogress = (e) => e.lengthComputable && onPct(Math.round((e.loaded / e.total) * 100));
    xhr.onload = () => (xhr.status >= 200 && xhr.status < 300 ? resolve() : reject(new Error(`Upload failed (${xhr.status})`)));
    xhr.onerror = () => reject(new Error("Upload failed: network error"));
    xhr.send(file);
  });
}

export default function UploadPage() {
  const { api, me } = useApi();
  const input = useRef<HTMLInputElement>(null);
  const [file, setFile] = useState<File | null>(null);
  const [caption, setCaption] = useState("");
  const [phase, setPhase] = useState<Phase>({ kind: "idle" });
  const typeOk = file ? ACCEPTED.includes(file.type as ContentType) : false;

  async function post() {
    if (!file || !typeOk) return;
    try {
      setPhase({ kind: "uploading", pct: 0 });
      const ticket = unwrap(
        await api.POST("/videos/uploads", {
          params: { header: { "Idempotency-Key": idempotencyKey() } },
          body: { content_type: file.type as ContentType, size_bytes: file.size, ...(caption.trim() ? { caption: caption.trim() } : {}) },
        }),
      );
      await putWithProgress(ticket.upload_url, file, ticket.required_headers, (pct) => setPhase({ kind: "uploading", pct }));
      unwrap(await api.POST("/videos/{video_id}/complete", { params: { path: { video_id: ticket.video_id } } }));
      setPhase({ kind: "done", videoId: ticket.video_id });
    } catch (e) {
      setPhase({ kind: "error", error: e as Error });
    }
  }

  const busy = phase.kind === "uploading";
  return (
    <AppShell studio>
      <div className="studio">
        <div className="studio-form">
          <input
            ref={input}
            type="file"
            accept={ACCEPTED.join(",")}
            hidden
            aria-label="Choose a video"
            onChange={(e) => {
              setFile(e.target.files?.[0] ?? null);
              setPhase({ kind: "idle" });
            }}
          />
          <div className="file-card">
            {file ? (
              <>
                <Icon name={typeOk ? "check_circle" : "error"} filled style={{ color: typeOk ? "var(--lp-accent)" : "var(--lp-live)" }} />
                <div className="grow">
                  <strong>{file.name}</strong>
                  <div className="muted small">
                    {(file.size / 1_000_000).toFixed(1)} MB · {typeOk ? file.type : "MP4, MOV or WebM only"}
                  </div>
                </div>
                <button type="button" className="link-btn" onClick={() => input.current?.click()} disabled={busy}>
                  Replace
                </button>
              </>
            ) : (
              <>
                <Icon name="upload" />
                <div className="grow">
                  <strong>Select a video to upload</strong>
                  <div className="muted small">MP4, MOV or WebM</div>
                </div>
                <Button variant="primary" onClick={() => input.current?.click()}>Select file</Button>
              </>
            )}
          </div>

          <h2 className="lp-section-label">Description</h2>
          <div className="lp-field description">
            <textarea
              className="lp-input"
              rows={4}
              maxLength={MAX_CAPTION}
              placeholder="Describe your video. Add #hashtags."
              aria-label="Description"
              value={caption}
              onChange={(e) => setCaption(e.target.value)}
            />
            <div className="row between muted small">
              <span># Hashtags</span>
              <span>
                {caption.length}/{MAX_CAPTION}
              </span>
            </div>
          </div>

          {phase.kind === "uploading" ? (
            <div className="progress" role="progressbar" aria-valuenow={phase.pct} aria-valuemin={0} aria-valuemax={100} aria-label="Upload progress">
              <span style={{ width: `${phase.pct}%` }} />
            </div>
          ) : null}
          {phase.kind === "error" ? <ProblemNotice title="Upload failed" detail={phase.error.message} /> : null}
          {phase.kind === "done" ? (
            <div className="lp-problem done" role="status">
              <strong>Uploaded.</strong> Your video is being checked and will appear in the feed once it is published.{" "}
              <Link href={`/v/${phase.videoId}`} className="link-btn">View video</Link>
            </div>
          ) : null}

          <div className="studio-actions">
            <Button variant="primary" onClick={() => void post()} disabled={!file || !typeOk || busy || phase.kind === "done"}>
              {busy ? "Uploading…" : "Post"}
            </Button>
            <Button
              variant="ghost"
              onClick={() => {
                setFile(null);
                setCaption("");
                setPhase({ kind: "idle" });
              }}
              disabled={busy}
            >
              Discard
            </Button>
          </div>
        </div>
        <aside className="studio-preview" aria-label="Preview">
          <div className="phone">
            <div className="lp-video-placeholder phone-screen">
              <span>Preview</span>
              <div className="phone-caption">
                <strong>{me?.handle ?? "you"}</strong>
                <div>{renderCaption(caption.slice(0, 80))}{caption.length > 80 ? "…" : ""}</div>
              </div>
            </div>
          </div>
        </aside>
      </div>
    </AppShell>
  );
}
