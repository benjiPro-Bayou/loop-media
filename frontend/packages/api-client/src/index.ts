// Typed client for core-api. Types come from src/schema.ts, which is
// generated from the OpenAPI contract (npm run generate); never edit it.
import createClient, { type Middleware } from "openapi-fetch";
import type { components, paths } from "./schema";

export type { components, paths };
export { EventParser, openEventStream, type EventStreamOptions, type LoopEvent } from "./events";
export type Schemas = components["schemas"];
export type Video = Schemas["Video"];
export type Comment = Schemas["Comment"];
export type Problem = Schemas["Problem"];
export type Playback = Schemas["Playback"];

/** An RFC 9457 problem returned by the API, as an Error. */
export class ProblemError extends Error {
  readonly status: number;
  readonly problem: Problem;
  constructor(problem: Problem) {
    super(problem.detail ?? problem.title);
    this.name = "ProblemError";
    this.status = problem.status;
    this.problem = problem;
  }
}

export interface LoopClientOptions {
  /** Base URL including the version path, for example http://localhost:8080/v1 */
  baseUrl: string;
  /** Returns the current access token, or undefined when signed out. */
  getAccessToken: () => string | undefined | Promise<string | undefined>;
  fetch?: typeof globalThis.fetch;
}

/** A new Idempotency-Key for one create or money-moving request. */
export function idempotencyKey(): string {
  return crypto.randomUUID();
}

const RETRIES = 2;
const MAX_WAIT_S = 5;

/**
 * Reads are tried again, at most twice, when the gateway asks to slow down
 * (429) or the connection fails; a browser also reports a refused preflight
 * as a failed connection. Writes are never repeated.
 */
export function retryReads(send: (request: Request) => Promise<Response>, wait = (ms: number) => new Promise<void>((r) => setTimeout(r, ms))) {
  return async (request: Request): Promise<Response> => {
    if (request.method !== "GET") return send(request);
    for (let n = 0; ; n++) {
      let delay = n + 1;
      try {
        const res = await send(request.clone());
        if (res.status !== 429 || n === RETRIES) return res;
        const after = Number(res.headers.get("Retry-After"));
        if (after > 0) delay = Math.min(after, MAX_WAIT_S);
      } catch (e) {
        if (n === RETRIES || request.signal?.aborted) throw e;
      }
      await wait(delay * 1000);
      if (request.signal?.aborted) throw request.signal.reason;
    }
  };
}

export function createLoopClient(opts: LoopClientOptions) {
  // Looked up at each call, so a fetch replaced later (tests) is used.
  const client = createClient<paths>({ baseUrl: opts.baseUrl, fetch: retryReads((r) => (opts.fetch ?? globalThis.fetch)(r)) });
  const auth: Middleware = {
    async onRequest({ request }) {
      const token = await opts.getAccessToken();
      if (token) request.headers.set("Authorization", `Bearer ${token}`);
      return request;
    },
  };
  client.use(auth);
  return client;
}

export type LoopClient = ReturnType<typeof createLoopClient>;

/**
 * Unwraps an openapi-fetch result: returns data, or throws ProblemError.
 * Every error body from core-api is application/problem+json.
 */
export function unwrap<T>(res: { data?: T; error?: unknown; response: Response }): T {
  if (res.error !== undefined || !res.response.ok) {
    const e = res.error as Partial<Problem> | undefined;
    throw new ProblemError({
      type: e?.type ?? "about:blank",
      title: e?.title ?? res.response.statusText,
      status: e?.status ?? res.response.status,
      detail: e?.detail,
      instance: e?.instance,
    } as Problem);
  }
  return res.data as T;
}
export * from "./help";
