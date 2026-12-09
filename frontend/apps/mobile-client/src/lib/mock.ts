// Offline demo backend for mock-data builds (config.mockData: LOOP_MOCK_DATA=1
// or EXPO_PUBLIC_MOCK_DATA=1). It answers the core-api calls the app makes
// from bundled sample data kept in memory, so the APK runs with no Loop
// server, no Keycloak and no network. Nothing here is used, or reachable,
// in other builds: ApiProvider only passes mockFetch to the client and
// AuthProvider only skips Keycloak when config.mockData is set.
import type { Comment, Schemas, Video } from "@loop/api-client";
import { config } from "./config";

export const mock = config.mockData;

type User = Schemas["User"];

const uid = (n: number) => `a0000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const vid = (n: number) => `b0000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const cid = (n: number) => `c0000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();

const users: User[] = [
  { id: uid(1), handle: "loop.tester", display_name: "Loop Tester", created_at: ago(60 * 24 * 90) },
  { id: uid(2), handle: "nadia.jpg", display_name: "Nadia Jiménez", created_at: ago(60 * 24 * 400) },
  { id: uid(3), handle: "chef.amari", display_name: "Amari Cole", created_at: ago(60 * 24 * 300) },
  { id: uid(4), handle: "devin_r", display_name: "Devin Ross", created_at: ago(60 * 24 * 250) },
  { id: uid(5), handle: "mara.k", display_name: "Mara K", created_at: ago(60 * 24 * 200) },
  { id: uid(6), handle: "kai.builds", display_name: "Kai Builds", created_at: ago(60 * 24 * 180) },
  { id: uid(7), handle: "priya.s", display_name: "Priya Shah", created_at: ago(60 * 24 * 150) },
  { id: uid(8), handle: "lena.p", display_name: "Lena Park", created_at: ago(60 * 24 * 120) },
  { id: uid(9), handle: "theo.okafor", display_name: "Theo Okafor", created_at: ago(60 * 24 * 100) },
];
const me = users[0]!;

const captions: [number, string][] = [
  [2, "10 minute lemon pasta, one pan, zero regrets #onepandinner #weeknight"],
  [6, "turning a $20 thrift dresser into this. full flip in 60 seconds #diy #roomglowup"],
  [3, "pasta water is the secret, here is why #cooking #foodscience"],
  [7, "golden hour on the pier hits different #travel #sunset"],
  [4, "budget pasta for the week: $12 total. receipts in the comments #budget #mealprep"],
  [8, "my landlord when I ask for literally anything #comedy"],
  [5, "cacio e pepe without clumps, finally #onepandinner"],
  [9, "first time trying the slow-mo setting on the new camera #filmmaking"],
  [6, "small-space desk setup under $150 #roomglowup #wfh"],
  [2, "the crispy rice trick everyone asks about #onepandinner"],
  [7, "5am run club, week 6. legs are not okay #fitness"],
  [8, "rating every bakery on my street so you don't have to #food"],
  [1, "testing the new Loop app, hello world #firstpost"],
  [3, "knife skills in 30 seconds: the claw grip #cooking"],
  [4, "trying the viral cloud bread so you don't have to #food #comedy"],
  [9, "what 3 years of learning guitar sounds like #music"],
  [5, "pantry reorganise, before and after #organization"],
  [1, "my morning coffee routine, nothing fancy #coffee"],
  [6, "building a floating shelf with no visible brackets #diy"],
  [2, "dinner for 4 under $10, one pan #budget #onepandinner"],
];

const videos: Video[] = captions.map(([u, caption], i) => {
  const t = ago(15 + i * 97);
  return { id: vid(i + 1), creator_id: uid(u), state: "published", caption, created_at: t, published_at: t } as Video;
});

const commentBank = [
  "okay this is going in my saved folder",
  "the before/after is wild",
  "how long did this take you?",
  "trying this tonight",
  "need a part 2 please",
  "this is exactly my energy",
  "where did you get that pan?",
  "the sound choice is perfect",
];
const comments = new Map<string, Comment[]>();
videos.forEach((v, i) => {
  const n = 2 + ((i * 3) % 5);
  comments.set(
    v.id,
    Array.from({ length: n }, (_, j) => ({
      id: cid(i * 10 + j + 1),
      video_id: v.id,
      author_id: users[1 + ((i + j) % (users.length - 1))]!.id,
      body: commentBank[(i + j) % commentBank.length]!,
      created_at: ago(5 + j * 23),
    })),
  );
});

const byId = new Map(users.map((u) => [u.id, u]));

/** The handle of a demo account, for labels; undefined outside mock builds. */
export function mockHandle(id: string): string | undefined {
  return mock ? byId.get(id)?.handle : undefined;
}

const TINTS = ["#3b2a4a", "#1f3a3d", "#4a2f24", "#24344a", "#3d3a1f", "#2c4128", "#4a2433", "#2a2f4a"];
/** A background colour per demo video, so slides are easy to tell apart. */
export function mockTint(id: string): string | undefined {
  if (!mock) return undefined;
  let h = 0;
  for (const ch of id) h = (h * 31 + ch.charCodeAt(0)) >>> 0;
  return TINTS[h % TINTS.length];
}

// ---- request handling -------------------------------------------------

const json = (status: number, body: unknown) =>
  new Response(body === undefined ? null : JSON.stringify(body), {
    status,
    headers: { "Content-Type": status >= 400 ? "application/problem+json" : "application/json" },
  });
const problem = (status: number, title: string, detail?: string) => json(status, { type: "about:blank", title, status, detail });

function page<T>(items: T[], url: URL, max = 50) {
  const limit = Math.min(Math.max(Number(url.searchParams.get("limit")) || 20, 1), max);
  const start = Number(url.searchParams.get("cursor")) || 0;
  const end = start + limit;
  return { items: items.slice(start, end), next_cursor: end < items.length ? String(end) : null };
}

async function readBody(req: Request): Promise<Record<string, unknown>> {
  try {
    return (await req.json()) as Record<string, unknown>;
  } catch {
    return {};
  }
}

let seq = 1000;
const pendingUploads = new Map<string, string>();

/** A fetch that serves the demo API. Pass it to createLoopClient. */
export async function mockFetch(input: RequestInfo | URL, init?: RequestInit): Promise<Response> {
  const req = input instanceof Request ? input : new Request(input, init);
  const url = new URL(req.url);
  const path = url.pathname.replace(/^.*?\/v1(?=\/)/, "");
  const method = req.method.toUpperCase();
  // A short delay so loading states are visible, as on a real network.
  await new Promise((r) => setTimeout(r, 250));

  if (method === "GET" && path === "/users/me") return json(200, me);
  if (method === "GET" && path === "/feed") return json(200, page(videos, url));

  let m = path.match(/^\/videos\/([^/]+)\/comments$/);
  if (m) {
    const id = decodeURIComponent(m[1]!);
    if (!videos.some((v) => v.id === id)) return problem(404, "Not Found", "No such video.");
    const list = comments.get(id) ?? [];
    if (method === "GET") return json(200, page(list, url));
    if (method === "POST") {
      const body = String((await readBody(req)).body ?? "").trim();
      if (!body) return problem(400, "Bad Request", "Write a comment first.");
      const c: Comment = { id: cid(++seq), video_id: id, author_id: me.id, body, created_at: new Date().toISOString() };
      comments.set(id, [c, ...list]);
      return json(201, c);
    }
  }

  if (method === "POST" && path === "/videos/uploads") {
    const caption = String((await readBody(req)).caption ?? "");
    const id = vid(++seq);
    pendingUploads.set(id, caption);
    return json(201, {
      video_id: id,
      upload_url: `mock://uploads/${id}`,
      upload_method: "PUT",
      required_headers: {},
      expires_at: new Date(Date.now() + 3600_000).toISOString(),
    });
  }

  m = path.match(/^\/videos\/([^/]+)\/complete$/);
  if (method === "POST" && m) {
    const id = decodeURIComponent(m[1]!);
    const caption = pendingUploads.get(id);
    if (caption === undefined) return problem(404, "Not Found", "No such upload.");
    pendingUploads.delete(id);
    const now = new Date().toISOString();
    const v = { id, creator_id: me.id, state: "published", caption, created_at: now, published_at: now } as Video;
    videos.unshift(v);
    comments.set(id, []);
    return json(202, v);
  }

  return problem(501, "Not in the demo", "This feature needs a Loop server and is not part of the offline demo build.");
}

/** Stands in for the upload PUT: reports progress, then succeeds. */
export function mockUpload(onPct: (n: number) => void): Promise<void> {
  return new Promise((resolve) => {
    let pct = 0;
    const t = setInterval(() => {
      pct = Math.min(100, pct + 20);
      onPct(pct);
      if (pct === 100) {
        clearInterval(t);
        resolve();
      }
    }, 200);
  });
}
