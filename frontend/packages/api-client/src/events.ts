// Live event stream (GET /v1/events, ADR 0032): Server-Sent Events read with
// fetch, so the access token goes in the Authorization header and never in
// a URL. Events carry IDs only; the app re-reads the item through the API.

/** One event from the stream. */
export interface LoopEvent {
  type: "ready" | "notification" | "message" | (string & {});
  data: Record<string, string>;
}

export interface EventStreamOptions {
  /** Base URL including the version path, for example http://localhost:8080/v1 */
  baseUrl: string;
  getAccessToken: () => string | undefined | Promise<string | undefined>;
  onEvent: (e: LoopEvent) => void;
  /** Connected or not; apps poll more while disconnected. */
  onStatus?: (connected: boolean) => void;
  /** A fetch whose Response.body is a ReadableStream (expo/fetch on React Native). */
  fetch?: typeof globalThis.fetch;
  /** Reconnect delays: base and cap, in ms. */
  retryBaseMs?: number;
  retryMaxMs?: number;
}

/** Parses event-stream text; feed it chunks, it returns complete events. */
export class EventParser {
  private buf = "";
  push(chunk: string): LoopEvent[] {
    this.buf += chunk.replace(/\r\n?/g, "\n");
    const out: LoopEvent[] = [];
    let i: number;
    while ((i = this.buf.indexOf("\n\n")) >= 0) {
      const block = this.buf.slice(0, i);
      this.buf = this.buf.slice(i + 2);
      let type = "message";
      const data: string[] = [];
      for (const line of block.split("\n")) {
        if (line.startsWith(":")) continue; // heartbeat comment
        const c = line.indexOf(":");
        const field = c < 0 ? line : line.slice(0, c);
        const value = c < 0 ? "" : line.slice(c + 1).replace(/^ /, "");
        if (field === "event") type = value;
        else if (field === "data") data.push(value);
      }
      if (data.length === 0) continue; // retry: lines, comments
      let parsed: Record<string, string> = {};
      try {
        const v: unknown = JSON.parse(data.join("\n"));
        if (v && typeof v === "object") parsed = v as Record<string, string>;
      } catch {
        continue;
      }
      out.push({ type, data: parsed });
    }
    return out;
  }
}

/**
 * Keeps one stream open, reconnecting with backoff and jitter, until the
 * returned function is called. The server ends each stream when the token
 * expires; the next connect takes a fresh token.
 */
export function openEventStream(opts: EventStreamOptions): () => void {
  const doFetch = opts.fetch ?? globalThis.fetch.bind(globalThis);
  const base = opts.retryBaseMs ?? 1000;
  const max = opts.retryMaxMs ?? 60_000;
  let stopped = false;
  let ctrl: AbortController | null = null;
  let timer: ReturnType<typeof setTimeout> | null = null;
  let failures = 0;

  const schedule = () => {
    if (stopped) return;
    const delay = Math.min(max, base * 2 ** Math.min(failures, 10));
    failures++;
    timer = setTimeout(() => void connect(), delay / 2 + Math.random() * (delay / 2));
  };

  const connect = async () => {
    if (stopped) return;
    ctrl = new AbortController();
    let opened = false;
    let started = 0;
    try {
      const token = await opts.getAccessToken();
      if (!token) return schedule();
      const res = await doFetch(`${opts.baseUrl}/events`, {
        headers: { Authorization: `Bearer ${token}`, Accept: "text/event-stream" },
        signal: ctrl.signal,
      });
      if (!res.ok || !res.body) return schedule();
      opened = true;
      started = Date.now();
      opts.onStatus?.(true);
      const reader = res.body.getReader();
      const decoder = new TextDecoder();
      const parser = new EventParser();
      for (;;) {
        const { done, value } = await reader.read();
        if (done) break;
        for (const e of parser.push(decoder.decode(value, { stream: true }))) opts.onEvent(e);
      }
    } catch {
      // Network error or abort: reconnect below unless stopped.
    } finally {
      if (opened) opts.onStatus?.(false);
    }
    // A stream that lasted (it ends at token expiry) reconnects at once;
    // one that ends quickly backs off, so a failing server is not hammered.
    if (opened && Date.now() - started >= 5000) {
      failures = 0;
      if (!stopped) void connect();
      return;
    }
    schedule();
  };

  void connect();
  return () => {
    stopped = true;
    if (timer) clearTimeout(timer);
    ctrl?.abort();
  };
}
