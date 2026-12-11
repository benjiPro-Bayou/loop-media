import { describe, expect, it } from "vitest";
import { EventParser, openEventStream, type LoopEvent } from "./events";

describe("EventParser", () => {
  it("parses events across chunks and skips comments and retry lines", () => {
    const p = new EventParser();
    expect(p.push("retry: 3000\n\nevent: ready\ndata: {}\n\n: ping\n\nevent: notif")).toEqual([{ type: "ready", data: {} }]);
    expect(p.push('ication\ndata: {"id":"n1","kind":"like"}\n\n')).toEqual([{ type: "notification", data: { id: "n1", kind: "like" } }]);
  });

  it("handles CRLF and drops malformed data", () => {
    const p = new EventParser();
    expect(p.push('event: message\r\ndata: {"conversation_id":"c"}\r\n\r\nevent: x\ndata: not json\n\n')).toEqual([
      { type: "message", data: { conversation_id: "c" } },
    ]);
  });
});

function streamResponse(chunks: string[]): Response {
  const enc = new TextEncoder();
  const body = new ReadableStream<Uint8Array>({
    start(c) {
      for (const ch of chunks) c.enqueue(enc.encode(ch));
      c.close();
    },
  });
  return new Response(body, { status: 200, headers: { "Content-Type": "text/event-stream" } });
}

describe("openEventStream", () => {
  it("sends the token in the header, delivers events and reconnects", async () => {
    const seen: { url: string; auth: string | null }[] = [];
    const events: LoopEvent[] = [];
    const statuses: boolean[] = [];
    let calls = 0;
    const fetch = (async (url: string, init?: RequestInit) => {
      calls++;
      seen.push({ url, auth: new Headers(init?.headers).get("Authorization") });
      if (calls === 1) return new Response("{}", { status: 503 });
      return streamResponse(["event: ready\ndata: {}\n\n", 'event: message\ndata: {"conversation_id":"c1","message_id":"m1"}\n\n']);
    }) as unknown as typeof globalThis.fetch;
    const stop = openEventStream({
      baseUrl: "http://api.test/v1",
      getAccessToken: () => "t0k",
      fetch,
      onEvent: (e) => events.push(e),
      onStatus: (s) => statuses.push(s),
      retryBaseMs: 1,
      retryMaxMs: 5,
    });
    await new Promise((r) => setTimeout(r, 60));
    stop();
    expect(seen[0]).toEqual({ url: "http://api.test/v1/events", auth: "Bearer t0k" });
    expect(events.slice(0, 2)).toEqual([
      { type: "ready", data: {} },
      { type: "message", data: { conversation_id: "c1", message_id: "m1" } },
    ]);
    expect(statuses.slice(0, 2)).toEqual([true, false]);
    expect(calls).toBeGreaterThan(2); // retried after the 503 and after the stream ended
  });

  it("does not connect without a token", async () => {
    let calls = 0;
    const stop = openEventStream({
      baseUrl: "http://api.test/v1",
      getAccessToken: () => undefined,
      fetch: (async () => {
        calls++;
        return new Response("");
      }) as unknown as typeof globalThis.fetch,
      onEvent: () => undefined,
      retryBaseMs: 1,
      retryMaxMs: 2,
    });
    await new Promise((r) => setTimeout(r, 20));
    stop();
    expect(calls).toBe(0);
  });
});
