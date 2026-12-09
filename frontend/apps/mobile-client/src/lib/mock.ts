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

// Engagement and social state of the demo account (kept in memory).
const liked = new Set<string>([vid(2), vid(5)]);
const saved = new Set<string>([vid(3)]);
const following = new Set<string>([uid(2), uid(6)]);
const blocked = new Set<string>();
const followers: Record<string, number> = { [uid(1)]: 128, [uid(2)]: 1204118, [uid(3)]: 48210, [uid(4)]: 9120, [uid(5)]: 310442, [uid(6)]: 77100, [uid(7)]: 5320, [uid(8)]: 2100, [uid(9)]: 880 };
const baseLikes = (id: string) => (Number(id.slice(-4)) * 7919) % 250000;

type Notification = Schemas["Notification"];
const notifications: Notification[] = [
  { kind: "like", actor: 5, video: 13, m: 2 },
  { kind: "follow", actor: 7, m: 14 },
  { kind: "comment", actor: 4, video: 18, m: 32 },
  { kind: "follow", actor: 8, m: 300 },
  { kind: "like", actor: 2, video: 18, m: 900 },
].map((n, i) => ({
  id: cid(500 + i),
  kind: n.kind as Notification["kind"],
  actor_id: uid(n.actor),
  video_id: n.video ? vid(n.video) : null,
  comment_id: null,
  report_id: null,
  status: "",
  read: i > 2,
  created_at: ago(n.m),
}));

type Message = Schemas["Message"];
type Conversation = Schemas["Conversation"];
const threads: [number, [boolean, string, number][]][] = [
  [9, [[false, "did you see the lemon pasta one", 40], [true, "making this tomorrow, no question", 30], [false, "you bring the parmesan", 26]]],
  [7, [[false, "your desk setup video is so good", 120], [false, "where is the lamp from?", 118]]],
  [6, [[false, "going live at 9, come through", 400]]],
  [8, [[true, "haha that's exactly my landlord", 3000]]],
];
const messages = new Map<string, Message[]>();
const conversations: Conversation[] = threads.map(([u, msgs], i) => {
  const id = cid(800 + i);
  const list = msgs.map(([mine, body, m], j) => ({ id: cid(900 + i * 10 + j), conversation_id: id, sender_id: mine ? me.id : uid(u), body, created_at: ago(m) }));
  messages.set(id, list.slice().reverse());
  const last = list[list.length - 1]!;
  return { id, other_user_id: uid(u), last_message: last, unread: last.sender_id !== me.id && i < 3, updated_at: last.created_at };
});

type Report = Schemas["Report"];
const reports: Report[] = [
  { id: cid(700), target_type: "video", target_id: vid(4), reason: "Spam or scams", sub_reason: "Fake giveaway or money scam", details: "", at_ms: null, status: "action_taken", decision_note: "Video removed", created_at: ago(60 * 24 * 7), decided_at: ago(60 * 24 * 6) },
  { id: cid(701), target_type: "user", target_id: uid(5), reason: "Misinformation", sub_reason: "Health or medical", details: "", at_ms: null, status: "no_violation", decision_note: "No violation found", created_at: ago(60 * 24 * 12), decided_at: ago(60 * 24 * 11) },
];

function profile(u: User): Schemas["UserProfile"] {
  return {
    ...u,
    followers_count: (followers[u.id] ?? 0) + (following.has(u.id) ? 1 : 0),
    following_count: u.id === me.id ? following.size : 87,
    likes_count: videos.filter((v) => v.creator_id === u.id).reduce((n, v) => n + baseLikes(v.id), 0),
    viewer_follows: following.has(u.id),
    viewer_blocks: blocked.has(u.id),
  };
}
const visible = () => videos.filter((v) => !blocked.has(v.creator_id));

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
  body === undefined
    ? new Response(null, { status })
    : new Response(JSON.stringify(body), {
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

  const q = (url.searchParams.get("q") ?? "").trim().toLowerCase().replace(/^@/, "");
  if (method === "GET" && path === "/users/me") return json(200, me);
  if (method === "GET" && path === "/feed") return json(200, page(visible(), url));
  if (method === "GET" && path === "/search/users")
    return json(200, page(users.filter((u) => u.id !== me.id && (u.handle.includes(q) || u.display_name.toLowerCase().includes(q))), url));
  if (method === "GET" && path === "/search/videos")
    return json(200, page(visible().filter((v) => v.caption.toLowerCase().includes(q)), url));

  let m = path.match(/^\/users\/([^/]+)(\/videos|\/follow|\/block)?$/);
  if (m) {
    const u = byId.get(decodeURIComponent(m[1]!));
    if (!u) return problem(404, "Not Found", "No such user.");
    if (!m[2] && method === "GET") return json(200, profile(u));
    if (m[2] === "/videos" && method === "GET") return json(200, page(videos.filter((v) => v.creator_id === u.id), url));
    const set = m[2] === "/follow" ? following : m[2] === "/block" ? blocked : null;
    if (set && method === "PUT") return set.add(u.id), json(204, undefined);
    if (set && method === "DELETE") return set.delete(u.id), json(204, undefined);
  }

  m = path.match(/^\/videos\/([^/]+)\/(like|save|stats)$/);
  if (m) {
    const id = decodeURIComponent(m[1]!);
    if (!videos.some((v) => v.id === id)) return problem(404, "Not Found", "No such video.");
    const set = m[2] === "like" ? liked : saved;
    if (m[2] !== "stats" && method === "PUT") return set.add(id), json(204, undefined);
    if (m[2] !== "stats" && method === "DELETE") return set.delete(id), json(204, undefined);
    if (m[2] === "stats" && method === "GET")
      return json(200, {
        likes_count: baseLikes(id) + (liked.has(id) ? 1 : 0),
        comments_count: comments.get(id)?.length ?? 0,
        saves_count: Math.round(baseLikes(id) / 9) + (saved.has(id) ? 1 : 0),
        liked: liked.has(id),
        saved: saved.has(id),
      });
  }

  if (method === "POST" && path === "/reports") {
    const b = await readBody(req);
    const r: Report = {
      id: cid(++seq),
      target_type: (b.target_type as Report["target_type"]) ?? "video",
      target_id: String(b.target_id ?? ""),
      reason: String(b.reason ?? ""),
      sub_reason: String(b.sub_reason ?? ""),
      details: String(b.details ?? ""),
      at_ms: typeof b.at_ms === "number" ? b.at_ms : null,
      status: "open",
      decision_note: "",
      created_at: new Date().toISOString(),
      decided_at: null,
    };
    reports.unshift(r);
    if (b.block === true && r.target_type === "user") blocked.add(r.target_id);
    return json(201, r);
  }
  if (method === "GET" && path === "/reports/mine") return json(200, page(reports, url));

  if (method === "GET" && path === "/notifications") return json(200, page(notifications, url));
  if (method === "GET" && path === "/notifications/unread") return json(200, { count: notifications.filter((n) => !n.read).length });
  if (method === "POST" && path === "/notifications/read") return notifications.forEach((n) => (n.read = true)), json(204, undefined);

  if (method === "GET" && path === "/conversations") return json(200, page(conversations.filter((c) => !blocked.has(c.other_user_id)), url));
  if (method === "POST" && path === "/conversations") {
    const other = String((await readBody(req)).user_id ?? "");
    if (!byId.has(other) || other === me.id) return problem(404, "Not Found", "No such user.");
    let c = conversations.find((x) => x.other_user_id === other);
    if (!c) {
      c = { id: cid(++seq), other_user_id: other, unread: false, updated_at: new Date().toISOString() };
      conversations.unshift(c);
      messages.set(c.id, []);
    }
    return json(200, c);
  }
  m = path.match(/^\/conversations\/([^/]+)\/(messages|read)$/);
  if (m) {
    const c = conversations.find((x) => x.id === decodeURIComponent(m![1]!));
    if (!c) return problem(404, "Not Found", "No such conversation.");
    const list = messages.get(c.id) ?? [];
    if (m[2] === "read" && method === "POST") return (c.unread = false), json(204, undefined);
    if (m[2] === "messages" && method === "GET") return json(200, page(list, url));
    if (m[2] === "messages" && method === "POST") {
      const body = String((await readBody(req)).body ?? "").trim();
      if (!body) return problem(400, "Bad Request", "Write a message first.");
      const msg: Message = { id: cid(++seq), conversation_id: c.id, sender_id: me.id, body, created_at: new Date().toISOString() };
      list.unshift(msg);
      messages.set(c.id, list);
      Object.assign(c, { last_message: msg, updated_at: msg.created_at, unread: false });
      conversations.sort((a, b) => b.updated_at.localeCompare(a.updated_at));
      return json(201, msg);
    }
  }

  m = path.match(/^\/videos\/([^/]+)\/comments$/);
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
