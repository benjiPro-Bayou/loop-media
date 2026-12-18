"use client";
import { idempotencyKey, unwrap, type Schemas } from "@loop/api-client";
import { Button, Icon, ProblemNotice, Toggle } from "@loop/ui";
import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { AppShell } from "@/components/AppShell";
import { renderCaption } from "@/components/VideoCard";
import { useApi } from "@/lib/api";

// W5 Upload studio: file status, description, cover, location, who can
// watch, comment and Duet switches, schedule, phone preview, Post (ADR
// 0045). The file goes straight to object storage on a presigned URL; the
// API never sees the bytes. The cover is a frame time: the media pipeline
// cuts the thumbnail there.
type ContentType = Schemas["StartUploadRequest"]["content_type"];
type Audience = Schemas["VideoAudience"];
const AUDIENCES: { value: Audience; label: string }[] = [
  { value: "everyone", label: "Everyone" },
  { value: "friends", label: "Friends" },
  { value: "only_me", label: "Only you" },
];
const MAX_LOCATION = 60;
const MIN_AHEAD_MS = 15 * 60_000;
const MAX_AHEAD_MS = 30 * 24 * 3_600_000;

/** A Date as the value of an <input type="datetime-local"> (local time). */
function localInput(d: Date): string {
  const z = new Date(d.getTime() - d.getTimezoneOffset() * 60_000);
  return z.toISOString().slice(0, 16);
}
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
  const [location, setLocation] = useState("");
  const [audience, setAudience] = useState<Audience>("everyone");
  const [comments, setComments] = useState(true);
  const [duet, setDuet] = useState(true);
  const [schedule, setSchedule] = useState(false);
  const [when, setWhen] = useState(() => localInput(new Date(Date.now() + 3_600_000)));
  const [coverMs, setCoverMs] = useState(1000);
  const [durationMs, setDurationMs] = useState(0);
  const [src, setSrc] = useState<string | null>(null);
  const coverVideo = useRef<HTMLVideoElement>(null);
  const typeOk = file ? ACCEPTED.includes(file.type as ContentType) : false;

  // A local object URL lets the cover picker and the preview show frames
  // before anything is uploaded.
  useEffect(() => {
    if (!file || !typeOk) {
      setSrc(null);
      return;
    }
    const url = URL.createObjectURL(file);
    setSrc(url);
    setCoverMs(1000);
    setDurationMs(0);
    return () => URL.revokeObjectURL(url);
  }, [file, typeOk]);
  useEffect(() => {
    if (coverVideo.current) coverVideo.current.currentTime = coverMs / 1000;
  }, [coverMs, src]);

  const publishAt = schedule ? new Date(when) : null;
  const ahead = publishAt ? publishAt.getTime() - Date.now() : 0;
  const scheduleOk = !publishAt || (!Number.isNaN(ahead) && ahead >= MIN_AHEAD_MS && ahead <= MAX_AHEAD_MS);

  async function post() {
    if (!file || !typeOk) return;
    try {
      setPhase({ kind: "uploading", pct: 0 });
      const ticket = unwrap(
        await api.POST("/videos/uploads", {
          params: { header: { "Idempotency-Key": idempotencyKey() } },
          body: {
            content_type: file.type as ContentType,
            size_bytes: file.size,
            ...(caption.trim() ? { caption: caption.trim() } : {}),
            audience,
            allow_comments: comments,
            allow_duet: duet,
            ...(location.trim() ? { location: location.trim() } : {}),
            ...(durationMs > 0 ? { cover_ms: Math.round(coverMs) } : {}),
            ...(publishAt ? { publish_at: publishAt.toISOString() } : {}),
          },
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

          <h2 className="lp-section-label">Cover</h2>
          <div className="lp-field cover-field">
            {src ? (
              <>
                <video
                  ref={coverVideo}
                  src={src}
                  muted
                  playsInline
                  preload="auto"
                  className="cover-frame"
                  aria-label="Cover frame"
                  onLoadedMetadata={(e) => {
                    const ms = Math.floor(e.currentTarget.duration * 1000);
                    setDurationMs(Number.isFinite(ms) ? ms : 0);
                    setCoverMs((c) => (Number.isFinite(ms) ? Math.min(c, Math.max(ms - 200, 0)) : c));
                  }}
                />
                <div className="grow">
                  <label htmlFor="cover">Cover frame at {(coverMs / 1000).toFixed(1)} s</label>
                  <input
                    id="cover"
                    type="range"
                    min={0}
                    max={Math.max(durationMs - 200, 0)}
                    step={100}
                    value={coverMs}
                    disabled={durationMs === 0 || busy}
                    onChange={(e) => setCoverMs(Number(e.target.value))}
                  />
                </div>
              </>
            ) : (
              <span className="muted small">Select a video to pick the frame people see before it plays.</span>
            )}
          </div>

          <div className="options-grid">
            <div className="lp-field">
              <label htmlFor="location">Location</label>
              <input id="location" className="lp-input" maxLength={MAX_LOCATION} placeholder="Add a place" value={location} onChange={(e) => setLocation(e.target.value)} />
            </div>
            <div className="lp-field">
              <label htmlFor="audience">Who can watch this video</label>
              <select id="audience" className="lp-input" value={audience} onChange={(e) => setAudience(e.target.value as Audience)}>
                {AUDIENCES.map((a) => (
                  <option key={a.value} value={a.value}>
                    {a.label}
                  </option>
                ))}
              </select>
            </div>
          </div>
          {audience !== "everyone" ? (
            <p className="muted small">
              {audience === "friends" ? "Only people you follow who follow you back can watch." : "Only you can watch."} It stays out of For You and search.
            </p>
          ) : null}

          <h2 className="lp-section-label">Allow people to</h2>
          <div className="switch-list">
            <div className="switch-row">
              <span>Comment</span>
              <Toggle checked={comments} onChange={setComments} label="Allow comments" />
            </div>
            <div className="switch-row">
              <span>Duet and Stitch</span>
              <Toggle checked={duet} onChange={setDuet} label="Allow Duet and Stitch" />
            </div>
            <div className="switch-row">
              <span>Schedule this post</span>
              <Toggle checked={schedule} onChange={setSchedule} label="Schedule this post" />
            </div>
          </div>
          {schedule ? (
            <div className="lp-field">
              <label htmlFor="when">Publish on</label>
              <input
                id="when"
                type="datetime-local"
                className="lp-input"
                value={when}
                min={localInput(new Date(Date.now() + MIN_AHEAD_MS))}
                max={localInput(new Date(Date.now() + MAX_AHEAD_MS))}
                onChange={(e) => setWhen(e.target.value)}
              />
              {!scheduleOk ? <div className="error small">Pick a time between 15 minutes and 30 days from now.</div> : null}
            </div>
          ) : null}

          {phase.kind === "uploading" ? (
            <div className="progress" role="progressbar" aria-valuenow={phase.pct} aria-valuemin={0} aria-valuemax={100} aria-label="Upload progress">
              <span style={{ width: `${phase.pct}%` }} />
            </div>
          ) : null}
          {phase.kind === "error" ? <ProblemNotice title="Upload failed" detail={phase.error.message} /> : null}
          {phase.kind === "done" ? (
            <div className="lp-problem done" role="status">
              <strong>Uploaded.</strong>{" "}
              {publishAt
                ? `Your video is being checked and will be published on ${publishAt.toLocaleString()}.`
                : "Your video is being checked and will appear in the feed once it is published."}{" "}
              <Link href={`/v/${phase.videoId}`} className="link-btn">View video</Link>
            </div>
          ) : null}

          <div className="studio-actions">
            <Button variant="primary" onClick={() => void post()} disabled={!file || !typeOk || !scheduleOk || busy || phase.kind === "done"}>
              {busy ? "Uploading…" : schedule ? "Schedule" : "Post"}
            </Button>
            <Button
              variant="ghost"
              onClick={() => {
                setFile(null);
                setCaption("");
                setLocation("");
                setAudience("everyone");
                setComments(true);
                setDuet(true);
                setSchedule(false);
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
              {src ? <video src={src} muted playsInline autoPlay loop className="phone-video" aria-hidden /> : <span>Preview</span>}
              <div className="phone-caption">
                <strong>{me?.handle ?? "you"}</strong>
                {location.trim() ? (
                  <div className="phone-place">
                    <Icon name="location_on" size={12} /> {location.trim()}
                  </div>
                ) : null}
                <div>{renderCaption(caption.slice(0, 80))}{caption.length > 80 ? "…" : ""}</div>
              </div>
            </div>
          </div>
        </aside>
      </div>
    </AppShell>
  );
}
