import { describe, expect, it } from "vitest";
import { createLoopClient, idempotencyKey, ProblemError, unwrap } from "./index";

function fakeFetch(status: number, body: unknown, seen: Request[]) {
  return async (input: Request | string | URL, init?: RequestInit) => {
    const req = input instanceof Request ? input : new Request(input, init);
    seen.push(req);
    const type = status >= 400 ? "application/problem+json" : "application/json";
    return new Response(JSON.stringify(body), { status, headers: { "Content-Type": type } });
  };
}

describe("createLoopClient", () => {
  it("sends the bearer token and returns typed data", async () => {
    const seen: Request[] = [];
    const me = { id: "0b9a2c6e-3c55-4f1c-9a43-2f0f3b6d9a10", handle: "sam", display_name: "Sam", created_at: "2026-12-08T10:00:00Z" };
    const api = createLoopClient({ baseUrl: "http://api.test/v1", getAccessToken: () => "t0k", fetch: fakeFetch(200, me, seen) });
    const data = unwrap(await api.GET("/users/me"));
    expect(data).toEqual(me);
    expect(seen[0]?.url).toBe("http://api.test/v1/users/me");
    expect(seen[0]?.headers.get("Authorization")).toBe("Bearer t0k");
  });

  it("omits Authorization when signed out", async () => {
    const seen: Request[] = [];
    const api = createLoopClient({ baseUrl: "http://api.test/v1", getAccessToken: () => undefined, fetch: fakeFetch(200, { items: [] }, seen) });
    await api.GET("/feed");
    expect(seen[0]?.headers.has("Authorization")).toBe(false);
  });

  it("turns problem+json into ProblemError", async () => {
    const problem = { type: "https://loop.example/problems/forbidden", title: "Forbidden", status: 403, detail: "finance role required" };
    const api = createLoopClient({ baseUrl: "http://api.test/v1", getAccessToken: () => "t", fetch: fakeFetch(403, problem, []) });
    const res = await api.GET("/admin/connectors");
    expect(() => unwrap(res)).toThrowError(ProblemError);
    try {
      unwrap(res);
    } catch (e) {
      expect((e as ProblemError).status).toBe(403);
      expect((e as ProblemError).message).toBe("finance role required");
    }
  });
});

describe("idempotencyKey", () => {
  it("is a fresh UUID each time", () => {
    const a = idempotencyKey();
    expect(a).toMatch(/^[0-9a-f-]{36}$/);
    expect(idempotencyKey()).not.toBe(a);
  });
});
